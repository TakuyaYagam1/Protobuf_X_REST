package handler

import (
	"context"
	"net/http"
	"remember/internal/handler/dto"
	"remember/internal/usecase"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/google/uuid"
)

type EventPublisher interface {
	Publish(ctx context.Context, channel string, message interface{}) error
}

type UserHandler struct {
	userUsecase *usecase.UserUsecase
}

func NewUserHandler(userUsecase *usecase.UserUsecase) *UserHandler {
	return &UserHandler{
		userUsecase: userUsecase,
	}
}

func (h *UserHandler) CreateUser(c *gin.Context) {
	var req dto.CreateUserRequest

	if err := c.ShouldBindWith(&req, binding.ProtoBuf); err != nil {
		c.ProtoBuf(http.StatusBadRequest, &dto.ErrorResponse{
			Error: "invalid protobuf payload: " + err.Error(),
		})
		return
	}

	err := h.userUsecase.CreateUser(
		c.Request.Context(),
		req.GetUsername(),
		req.GetEmail(),
		req.GetPassword(),
	)
	if err != nil {
		c.ProtoBuf(http.StatusInternalServerError, &dto.ErrorResponse{
			Error: err.Error(),
		})
		return
	}

	c.ProtoBuf(http.StatusCreated, &dto.MessageResponse{
		Message: "User created successfully",
	})
}

func (h *UserHandler) GetUserByID(c *gin.Context) {
	idStr := c.Param("id")

	id, err := uuid.Parse(idStr)
	if err != nil {
		c.ProtoBuf(http.StatusBadRequest, &dto.ErrorResponse{
			Error: "invalid user id format",
		})
		return
	}

	user, err := h.userUsecase.GetUserByID(c.Request.Context(), id)
	if err != nil {
		c.ProtoBuf(http.StatusInternalServerError, &dto.ErrorResponse{
			Error: err.Error(),
		})
		return
	}

	c.ProtoBuf(http.StatusOK, &dto.UserResponse{
		Id:        user.ID.String(),
		Username:  user.Username,
		Email:     user.Email,
		CreatedAt: user.CreatedAt.Format("2006-01-02T15:04:05Z"),
	})
}

func (h *UserHandler) GetUserByEmail(c *gin.Context) {
	email := c.Param("email")

	user, err := h.userUsecase.GetUserByEmail(c.Request.Context(), email)
	if err != nil {
		c.ProtoBuf(http.StatusInternalServerError, &dto.ErrorResponse{
			Error: err.Error(),
		})
		return
	}

	c.ProtoBuf(http.StatusOK, &dto.UserResponse{
		Id:        user.ID.String(),
		Username:  user.Username,
		Email:     user.Email,
		CreatedAt: user.CreatedAt.Format("2006-01-02T15:04:05Z"),
	})
}

func (h *UserHandler) UpdateUser(c *gin.Context) {
	var req dto.UpdateUserRequest

	if err := c.ShouldBindWith(&req, binding.ProtoBuf); err != nil {
		c.ProtoBuf(http.StatusBadRequest, &dto.ErrorResponse{
			Error: "invalid protobuf payload",
		})
		return
	}

	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.ProtoBuf(http.StatusBadRequest, &dto.ErrorResponse{
			Error: "invalid user id format",
		})
		return
	}

	err = h.userUsecase.UpdateUser(c.Request.Context(), usecase.UpdateUserCommand{
		ID:       id,
		Username: req.GetUsername(),
		Email:    req.GetEmail(),
		Password: req.GetPassword(),
	})
	if err != nil {
		c.ProtoBuf(http.StatusInternalServerError, &dto.ErrorResponse{
			Error: err.Error(),
		})
		return
	}

	c.ProtoBuf(http.StatusOK, &dto.MessageResponse{
		Message: "User updated successfully",
	})
}

func (h *UserHandler) DeleteUser(c *gin.Context) {
	idStr := c.Param("id")

	id, err := uuid.Parse(idStr)
	if err != nil {
		c.ProtoBuf(http.StatusBadRequest, &dto.ErrorResponse{
			Error: "invalid user id format",
		})
		return
	}

	err = h.userUsecase.DeleteUser(c.Request.Context(), id)
	if err != nil {
		c.ProtoBuf(http.StatusInternalServerError, &dto.ErrorResponse{
			Error: err.Error(),
		})
		return
	}

	c.ProtoBuf(http.StatusOK, &dto.MessageResponse{
		Message: "User deleted successfully",
	})
}
