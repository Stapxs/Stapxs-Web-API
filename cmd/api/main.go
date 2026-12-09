package main

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"

	"stapxs-web-api/hertz-api/internal/config"
	"stapxs-web-api/hertz-api/internal/handler"
	"stapxs-web-api/hertz-api/internal/middleware"
	"stapxs-web-api/hertz-api/internal/router"
	"stapxs-web-api/hertz-api/internal/service"
)

func main() {
	rand.Seed(time.Now().UnixNano())

	cfg := config.Load()

	textService, err := service.NewTextService()
	if err != nil {
		panic(err)
	}

	toolService := service.NewToolService()
	innerService := service.NewInnerService(cfg.HomeAddress, cfg.HomeToken)
	blogService := service.NewBlogService(cfg.BlogDir, cfg.BlogToken, cfg.BlogGitProxy, cfg.BlogGitStrategy)
	umamiService := service.NewUmamiService(cfg.UmamiSiteID, cfg.UmamiUser, cfg.UmamiPass)
	steamService := service.NewSteamService(cfg.SteamKey, cfg.SteamID)
	ssqqService, err := service.NewSSQQService(cfg.AFDToken, cfg.AFDUserID, cfg.GPGSignKey, umamiService)
	if err != nil {
		panic(err)
	}

	rootHandler := handler.NewRootHandler(cfg.AppVersion)
	textHandler := handler.NewTextHandler(textService)
	toolHandler := handler.NewToolHandler(toolService)
	innerHandler := handler.NewInnerHandler(innerService, blogService)
	ssqqHandler := handler.NewSSQQHandler(ssqqService)
	steamHandler := handler.NewSteamHandler(steamService)

	h := server.New(server.WithHostPorts(fmt.Sprintf(":%s", cfg.Port)))
	h.Use(middleware.Recovery())
	h.Use(middleware.RequestLogger())
	h.Use(func(ctx context.Context, c *app.RequestContext) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Next(ctx)
	})

	router.Register(h, rootHandler, textHandler, toolHandler, innerHandler, ssqqHandler, steamHandler)

	go h.Spin()
	waitForShutdown(h)
}

func waitForShutdown(h *server.Hertz) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	h.Close()
}
