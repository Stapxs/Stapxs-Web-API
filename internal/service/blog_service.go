package service

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// blogPullTimeout 限制单次 git pull 的最长执行时间，防止网络异常时请求无限挂起。
const blogPullTimeout = 5 * time.Minute

type BlogService struct {
	dir   string
	token string
}

func NewBlogService(blogDir string, updateToken string) *BlogService {
	return &BlogService{dir: blogDir, token: updateToken}
}

// CheckToken 校验请求携带的更新 Token。
// 使用常数时间比较避免时序攻击；Token 未配置时一律拒绝（fail-closed）。
func (s *BlogService) CheckToken(token string) bool {
	if s.token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) == 1
}

// Pull 在 BLOG_DIR 指向的博客目录中执行 git pull，返回命令输出。
func (s *BlogService) Pull(ctx context.Context) (string, error) {
	if s.dir == "" {
		return "", errors.New("BLOG_DIR 未配置")
	}

	info, err := os.Stat(s.dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("博客目录不存在: %s", s.dir)
	}

	ctx, cancel := context.WithTimeout(ctx, blogPullTimeout)
	defer cancel()

	// safe.directory=*：容器内以非 root 用户访问挂载的宿主仓库时，
	// 规避 git 的 dubious ownership 校验报错；
	// GIT_TERMINAL_PROMPT=0：私有仓库缺凭据时直接失败而不是挂起等待终端输入。
	cmd := exec.CommandContext(ctx, "git", "-c", "safe.directory=*", "pull")
	cmd.Dir = s.dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")

	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

	if err := cmd.Run(); err != nil {
		return output.String(), fmt.Errorf("git pull 执行失败: %w", err)
	}

	return output.String(), nil
}
