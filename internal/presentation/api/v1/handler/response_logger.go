package handler

import (
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"github.com/gin-gonic/gin"
)

func failWithLogger(c *gin.Context, err error, _ domainlogger.Logger) {
	fail(c, err)
}
