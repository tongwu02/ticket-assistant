package router

import (
	"net/http"
	"strconv"

	"ticket-assistant/service"

	"github.com/gin-gonic/gin"
)

func New(svc service.TicketService) *gin.Engine {
	r := gin.Default()
	r.Use(cors())

	r.POST("/api/tickets", func(c *gin.Context) {
		var in struct{ Title, Description string }
		if err := c.ShouldBindJSON(&in); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad json"})
			return
		}
		id, err := svc.Create(c.Request.Context(), in.Title, in.Description)
		if err != nil {
			c.JSON(500, gin.H{"error": "create failed"})
			return
		}
		c.JSON(200, gin.H{"id": id})
	})

	r.GET("/api/tickets/:id", func(c *gin.Context) {
		id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
		t, draft, sim, err := svc.Get(c.Request.Context(), id)
		if err != nil {
			c.JSON(404, gin.H{"error": "not found"})
			return
		}
		c.JSON(200, gin.H{
			"ticket":  t,
			"ai":      gin.H{"draft_reply": draft},
			"similar": sim,
		})
	})

	r.GET("/api/tickets", func(c *gin.Context) {
		offsetStr := c.DefaultQuery("offset", "0")
		limitStr := c.DefaultQuery("limit", "20")
		q := c.DefaultQuery("q", "")

		offset, err1 := strconv.Atoi(offsetStr)
		limit, err2 := strconv.Atoi(limitStr)
		if err1 != nil || err2 != nil || offset < 0 || limit <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bad offset/limit"})
			return
		}

		items, next, err := svc.List(c.Request.Context(), offset, limit, q)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "list failed"})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"items":       items,
			"next_offset": next, // -1 表示没有更多
		})
	})

	return r
}

func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PATCH,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}
