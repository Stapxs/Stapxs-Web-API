package service

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// blogPullTimeout 限制单次同步的最长执行时间，防止网络异常时请求无限挂起。
const blogPullTimeout = 5 * time.Minute

type BlogService struct {
	dir       string
	token     string
	proxyBase string
	strategy  string
}

func NewBlogService(blogDir string, updateToken string, gitProxy string, gitStrategy string) *BlogService {
	return &BlogService{
		dir:       blogDir,
		token:     updateToken,
		proxyBase: normalizeGitProxy(gitProxy),
		strategy:  normalizeGitStrategy(gitStrategy),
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

// normalizeGitStrategy 校验更新策略：
//   - reset（缺省）：fetch + reset --hard，强制与远端一致。适合自动部署镜像，
//     可自愈分叉、force-push 与中断的操作，但会丢弃服务器仓库的本地提交与未提交改动
//   - merge / rebase / ff-only：传统 git pull 的三种调和方式
func normalizeGitStrategy(gitStrategy string) string {
	switch s := strings.ToLower(strings.TrimSpace(gitStrategy)); s {
	case "merge", "rebase", "ff-only":
		return s
	default:
		return "reset"
	}
}

// gitArgs 返回所有 git 调用共用的命令行前缀。
func (s *BlogService) gitArgs() []string {
	// safe.directory=*：容器内以非 root 用户访问挂载的宿主仓库时，
	// 规避 git 的 dubious ownership 校验报错。
	args := []string{"-c", "safe.directory=*"}
	if s.proxyBase != "" {
		// url.<base>.insteadOf 为多值配置，两条规则分别覆盖 https 与 ssh 形式的远程地址，
		// 仅改写网络请求，不修改仓库 remote
		args = append(args,
			"-c", fmt.Sprintf("url.%s.insteadOf=https://github.com/", s.proxyBase),
			"-c", fmt.Sprintf("url.%s.insteadOf=git@github.com:", s.proxyBase),
		)
	}
	return args
}

// Pull 按配置的策略同步 BLOG_DIR 指向的博客仓库，返回命令输出。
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

	var output bytes.Buffer
	// runGit 执行 git 命令并把输出累积到 output。
	// GIT_TERMINAL_PROMPT=0：私有仓库缺凭据时直接失败而不是挂起等待终端输入。
	runGit := func(args ...string) error {
		cmd := exec.CommandContext(ctx, "git", append(s.gitArgs(), args...)...)
		cmd.Dir = s.dir
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		cmd.Stdout = &output
		cmd.Stderr = &output
		return cmd.Run()
	}
	// probe 静默执行 git 命令，返回去除首尾空白的输出（stderr 丢弃）。
	probe := func(args ...string) (string, bool) {
		cmd := exec.CommandContext(ctx, "git", append(s.gitArgs(), args...)...)
		cmd.Dir = s.dir
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = io.Discard
		if err := cmd.Run(); err != nil {
			return "", false
		}
		line := strings.TrimSpace(out.String())
		return line, line != ""
	}

	switch s.strategy {
	case "reset":
		if err := runGit("fetch", "origin"); err != nil {
			return output.String(), fmt.Errorf("git fetch 执行失败: %w", err)
		}

		// 重置目标：优先当前分支配置的上游（@{u}），其次 origin/<当前分支>
		target, ok := probe("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
		if !ok {
			if branch, found := probe("branch", "--show-current"); found {
				target = "origin/" + branch
			}
		}
		if target == "" {
			return output.String(), errors.New("无法确定跟踪分支：仓库处于分离 HEAD 且未配置上游")
		}

		if err := runGit("reset", "--hard", target); err != nil {
			return output.String(), fmt.Errorf("git reset 执行失败: %w", err)
		}
		return output.String(), nil

	case "merge", "rebase", "ff-only":
		flag := map[string]string{
			"merge":   "--no-rebase",
			"rebase":  "--rebase",
			"ff-only": "--ff-only",
		}[s.strategy]
		args := []string{"pull", flag}
		// 未配置分支上游时 git pull 无法确定合并目标，显式指定 origin <分支>
		if branch, found := probe("branch", "--show-current"); found {
			args = append(args, "origin", branch)
		}
		if err := runGit(args...); err != nil {
			return output.String(), fmt.Errorf("git pull 执行失败: %w", err)
		}
		return output.String(), nil
	}

	return output.String(), errors.New("未知更新策略: " + s.strategy)
}
