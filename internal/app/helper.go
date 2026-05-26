package app

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func GinLoggerAdapter(mw func(http.Handler) http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c.Request = r
			c.Next()
		})

		wrappedHandler := mw(nextHandler)
		wrappedHandler.ServeHTTP(c.Writer, c.Request)
		c.Abort()
	}
}
