package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type SteamService struct {
	apiKey     string
	steamID    string
	httpClient *http.Client
}

func NewSteamService(apiKey string, steamID string) *SteamService {
	return &SteamService{
		apiKey:     apiKey,
		steamID:    steamID,
		httpClient: &http.Client{Timeout: 8 * time.Second},
	}
}

// SteamPlayerStatus 是筛选后的 Steam 玩家状态。
// personastate: 0 离线、1 在线、2 忙碌、3 离开、4 打盹、5 想交易、6 想玩游戏
// gameid 与 gameextrainfo 同时出现表示该用户此刻正在游戏中（未在游戏时省略）。
type SteamPlayerStatus struct {
	PersonaName   string `json:"personaname"`
	ProfileURL    string `json:"profileurl"`
	Avatar        string `json:"avatar"`
	PersonaState  int    `json:"personastate"`
	GameID        string `json:"gameid,omitempty"`
	GameExtraInfo string `json:"gameextrainfo,omitempty"`
}

type steamSummariesResponse struct {
	Response struct {
		Players []struct {
			PersonaName   string `json:"personaname"`
			ProfileURL    string `json:"profileurl"`
			Avatar        string `json:"avatar"`
			PersonaState  int    `json:"personastate"`
			GameID        string `json:"gameid"`
			GameExtraInfo string `json:"gameextrainfo"`
		} `json:"players"`
	} `json:"response"`
}

func (s *SteamService) GetPlayerStatus() map[string]any {
	if s.apiKey == "" || s.steamID == "" {
		return map[string]any{
			"status": 500,
			"data":   "STEAM_KEY 或 STEAM_ID 未配置",
		}
	}

	url := fmt.Sprintf(
		"https://api.steampowered.com/ISteamUser/GetPlayerSummaries/v2/?key=%s&steamids=%s",
		s.apiKey, s.steamID,
	)

	resp, err := s.httpClient.Get(url)
	if err != nil {
		return map[string]any{
			"status": 500,
			"data":   err.Error(),
		}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return map[string]any{
			"status": 500,
			"data":   err.Error(),
		}
	}

	if resp.StatusCode != http.StatusOK {
		return map[string]any{
			"status": resp.StatusCode,
			"data":   fmt.Sprintf("Steam API 返回异常状态码：%s", resp.Status),
		}
	}

	var payload steamSummariesResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return map[string]any{
			"status": 500,
			"data":   err.Error(),
		}
	}

	if len(payload.Response.Players) == 0 {
		return map[string]any{
			"status": 404,
			"data":   "未找到该 Steam 用户",
		}
	}

	player := payload.Response.Players[0]
	return map[string]any{
		"status": 200,
		"data": SteamPlayerStatus{
			PersonaName:   player.PersonaName,
			ProfileURL:    player.ProfileURL,
			Avatar:        player.Avatar,
			PersonaState:  player.PersonaState,
			GameID:        player.GameID,
			GameExtraInfo: player.GameExtraInfo,
		},
	}
}
