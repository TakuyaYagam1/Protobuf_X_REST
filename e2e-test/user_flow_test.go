//go:build e2e

package e2etest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	coderWS "github.com/coder/websocket"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/protobuf/proto"

	"remember/internal/handler/dto"
)

func TestE2E_CreateUser_PublishesEventToWebSocket(t *testing.T) {
	env := setupE2E(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	conn, _, err := coderWS.Dial(ctx, env.wsURL, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = conn.Close(coderWS.StatusNormalClosure, "test complete")
	})

	time.Sleep(250 * time.Millisecond)

	username := "e2euser"
	email := "e2e@example.com"
	password := "Password1!"

	resp := createUserViaHTTP(t, ctx, env.baseURL, &dto.CreateUserRequest{
		Username: username,
		Email:    email,
		Password: password,
	})
	require.Equal(t, "User created successfully", resp.GetMessage())

	createdUser, err := env.userRepo.GetByEmail(ctx, email)
	require.NoError(t, err)
	require.Equal(t, username, createdUser.Username)
	require.Equal(t, email, createdUser.Email)
	require.NotEmpty(t, createdUser.PasswordHash)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(createdUser.PasswordHash), []byte(password)))

	gotUser := getUserByIDViaHTTP(t, ctx, env.baseURL, createdUser.ID.String())
	require.Equal(t, createdUser.ID.String(), gotUser.GetId())
	require.Equal(t, username, gotUser.GetUsername())
	require.Equal(t, email, gotUser.GetEmail())
	require.NotEmpty(t, gotUser.GetCreatedAt())

	event := readUserCreatedEvent(t, conn, email)
	require.Equal(t, "user_created", event["event_type"])
	require.Equal(t, username, event["username"])
	require.Equal(t, email, event["email"])
}

func createUserViaHTTP(t *testing.T, ctx context.Context, baseURL string, req *dto.CreateUserRequest) *dto.MessageResponse {
	t.Helper()

	body, err := proto.Marshal(req)
	require.NoError(t, err)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v1/users/", bytes.NewReader(body))
	require.NoError(t, err)
	httpReq.Header.Set("Content-Type", "application/x-protobuf")
	httpReq.Header.Set("Accept", "application/x-protobuf")

	httpResp, err := http.DefaultClient.Do(httpReq)
	require.NoError(t, err)
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, httpResp.StatusCode, string(respBody))

	var resp dto.MessageResponse
	require.NoError(t, proto.Unmarshal(respBody, &resp))

	return &resp
}

func getUserByIDViaHTTP(t *testing.T, ctx context.Context, baseURL string, id string) *dto.UserResponse {
	t.Helper()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/v1/users/"+id, nil)
	require.NoError(t, err)
	httpReq.Header.Set("Accept", "application/x-protobuf")

	httpResp, err := http.DefaultClient.Do(httpReq)
	require.NoError(t, err)
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, httpResp.StatusCode, string(respBody))

	var resp dto.UserResponse
	require.NoError(t, proto.Unmarshal(respBody, &resp))

	return &resp
}

func readUserCreatedEvent(t *testing.T, conn *coderWS.Conn, email string) map[string]string {
	t.Helper()

	readCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for {
		messageType, payload, err := conn.Read(readCtx)
		require.NoError(t, err)
		require.Equal(t, coderWS.MessageText, messageType)

		var event map[string]string
		if err := json.Unmarshal(payload, &event); err != nil {
			continue
		}
		if event["event_type"] == "user_created" && event["email"] == email {
			return event
		}
	}
}
