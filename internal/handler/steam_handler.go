package handler

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"stapxs-web-api/hertz-api/internal/service"
)

type SteamHandler struct {
	service *service.SteamService
}

func NewSteamHandler(s *service.SteamService) *SteamHandler {
	return &SteamHandler{service: s}
}

func (h *SteamHandler) GetPlayerStatus(ctx context.Context, c *app.RequestContext) {
	c.JSON(200, h.service.GetPlayerStatus())
}
