package api

import (
	"errors"
	"net/http"
	"strings"

	"cpa-usage/internal/quota"

	"github.com/gin-gonic/gin"
)

const quotaRefreshMaxAuthIndexes = 20

type quotaRefreshRequest struct {
	AuthIndexes []string `json:"auth_indexes"`
	Limit       int      `json:"limit"`
}

func registerQuotaRoutes(router gin.IRoutes, provider QuotaProvider) {
	router.POST("/quota/observations", func(c *gin.Context) {
		if provider == nil {
			writeInternalError(c, "quota provider is not configured", nil)
			return
		}

		// Observation reads only validate the requested page and do not use the
		// refresh queue's 20-account admission limit.
		var request quotaRefreshRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "auth_indexes are required"})
			return
		}
		if len(request.AuthIndexes) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "auth_indexes are required"})
			return
		}
		if request.Limit <= 0 {
			request.Limit = len(request.AuthIndexes)
		}

		response, err := provider.GetQuotaObservations(c.Request.Context(), quota.ObservationsRequest{
			AuthIndexes: request.AuthIndexes,
			Limit:       request.Limit,
		})
		if err != nil {
			switch {
			case errors.Is(err, quota.ErrValidation):
				c.JSON(http.StatusBadRequest, gin.H{"error": "auth_indexes are required"})
			default:
				writeInternalError(c, "quota observations lookup failed", err)
			}
			return
		}

		c.JSON(http.StatusOK, response)
	})

	router.POST("/quota/refresh", func(c *gin.Context) {
		if provider == nil {
			writeInternalError(c, "quota provider is not configured", nil)
			return
		}

		// 手动刷新会真正触发 provider 请求，所以在入口层限制当前页最多 20 条。
		var request quotaRefreshRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "auth_indexes are required"})
			return
		}
		if len(request.AuthIndexes) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "auth_indexes are required"})
			return
		}
		if len(request.AuthIndexes) > quotaRefreshMaxAuthIndexes {
			c.JSON(http.StatusBadRequest, gin.H{"error": "auth_indexes must not exceed 20"})
			return
		}
		if request.Limit <= 0 {
			request.Limit = quotaRefreshMaxAuthIndexes
		}
		if request.Limit > quotaRefreshMaxAuthIndexes {
			c.JSON(http.StatusBadRequest, gin.H{"error": "limit must not exceed 20"})
			return
		}

		response, err := provider.Refresh(c.Request.Context(), quota.RefreshRequest{
			AuthIndexes: request.AuthIndexes,
			Limit:       request.Limit,
		})
		if err != nil {
			switch {
			case errors.Is(err, quota.ErrValidation):
				c.JSON(http.StatusBadRequest, gin.H{"error": "auth_indexes are required"})
			default:
				writeInternalError(c, "quota refresh failed", err)
			}
			return
		}

		c.JSON(http.StatusOK, response)
	})

	router.GET("/quota/refresh/:task_id", func(c *gin.Context) {
		if provider == nil {
			writeInternalError(c, "quota provider is not configured", nil)
			return
		}
		taskID := strings.TrimSpace(c.Param("task_id"))
		if taskID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "task_id is required"})
			return
		}

		// 前端轮询只根据 task_id 查询任务状态，完成时直接带回本次观测结果。
		response, err := provider.GetRefreshTask(c.Request.Context(), taskID)
		if err != nil {
			switch {
			case errors.Is(err, quota.ErrTaskNotFound):
				c.JSON(http.StatusNotFound, gin.H{"error": "quota refresh task not found"})
			default:
				writeInternalError(c, "quota refresh task lookup failed", err)
			}
			return
		}

		c.JSON(http.StatusOK, response)
	})
}
