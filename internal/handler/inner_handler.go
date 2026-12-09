package handler

import (
	"context"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"stapxs-web-api/hertz-api/internal/service"
)

type InnerHandler struct {
	service     *service.InnerService
	blogService *service.BlogService
}

func NewInnerHandler(s *service.InnerService, blog *service.BlogService) *InnerHandler {
	return &InnerHandler{service: s, blogService: blog}
}

func (h *InnerHandler) GetHomeInfo(ctx context.Context, c *app.RequestContext) {
	id := c.Param("id")
	c.JSON(200, h.service.GetHomeInfo(id))
}

// UpdateBlog 校验请求头 token（或 X-Update-Token）与 BLOG_AUTO_UPDATE_TOKEN，
// 通过后按 BLOG_GIT_STRATEGY 策略（缺省 fetch + reset --hard）同步 BLOG_DIR 的博客仓库。
func (h *InnerHandler) UpdateBlog(ctx context.Context, c *app.RequestContext) {
	token := strings.TrimSpace(string(c.Request.Header.Peek("token")))
	if token == "" {
		token = strings.TrimSpace(string(c.Request.Header.Peek("X-Update-Token")))
	}
	if !h.blogService.CheckToken(token) {
		c.JSON(401, map[string]any{"error": "无效的更新 Token"})
		return
	}

	output, err := h.blogService.Pull(ctx)
	if err != nil {
		c.JSON(500, map[string]any{"error": err.Error(), "output": output})
		return
	}

	c.JSON(200, map[string]any{"status": "ok", "output": output})
}
