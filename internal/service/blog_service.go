package service

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// blogPullTimeout 限制单次 git pull 的最长执行时间，防止网络异常时请求无限挂起。
const blogPullTimeout = 5 * time.Minute

type BlogService struct {
	dir       string
	token     string
	proxyBase string
}

func NewBlogService(blogDir string, updateToken string, gitProxy string) *BlogService {
	return &BlogService{
		dir:       blogDir,
		token:     updateToken,
		proxyBase: normalizeGitProxy(gitProxy),
	}
}

// CheckToken 校验请求携带的更新 Token。
// 使用常数时间比较避免时序攻击；Token 未配置时一律拒绝（fail-closed）。
func (s *BlogService) CheckToken(token string) bool {
	if s.token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(s.token), []byte(token)) == 1
}

// normalizeGitProxy 把 BLOG_GIT_PROXY 归一化为 git url.<base>.insteadOf 的替换基址，
// 用于把 github.com 的远程地址改写为经过反代站的形式。
// 支持两种配置写法，均归一化为 ".../https://github.com/"：
//   - 反代站前缀：https://v4.gh-proxy.org
//   - 完整基址：  https://v4.gh-proxy.org/https://github.com/
func normalizeGitProxy(gitProxy string) string {
	base := strings.TrimRight(strings.TrimSpace(gitProxy), "/")
	if base == "" {
		return ""
	}
	if !strings.Contains(base, "/github.com") {
		base += "/https://github.com"
	}
	return base + "/"
}

// Pull 在 BLOG_DIR 指向的博客目录中执行 git pull，返回命令输出。
// 配置 BLOG_GIT_PROXY 时，https://github.com/ 与 git@github.com: 开头的
// 远程地址会被改写为经过反代站访问（仅改写本次请求，不修改仓库 remote）。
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
	args := []string{"-c", "safe.directory=*"}
	if s.proxyBase != "" {
		// url.<base>.insteadOf 为多值配置，两条规则分别覆盖 https 与 ssh 形式的远程地址
		args = append(args,
			"-c", fmt.Sprintf("url.%s.insteadOf=https://github.com/", s.proxyBase),
			"-c", fmt.Sprintf("url.%s.insteadOf=git@github.com:", s.proxyBase),
		)
	}
	args = append(args, "pull")

	cmd := exec.CommandContext(ctx, "git", args...)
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
