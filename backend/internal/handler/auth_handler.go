package handler

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"gp-sku-price-go/internal/model"
	"gp-sku-price-go/internal/security"
	"gp-sku-price-go/internal/store"
)

type AuthHandler struct {
	db    *store.DBStore
	cache *store.CacheQuotaStore
	jwt   *security.JWTManager
}

func NewAuthHandler(db *store.DBStore, cache *store.CacheQuotaStore, jwt *security.JWTManager) *AuthHandler {
	return &AuthHandler{db: db, cache: cache, jwt: jwt}
}

func (h *AuthHandler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *AuthHandler) Captcha(c *gin.Context) {
	var b [16]byte
	_, _ = rand.Read(b[:])
	uuid := hex.EncodeToString(b[:])
	n, _ := rand.Int(rand.Reader, big.NewInt(9000))
	code := fmt.Sprintf("%04d", 1000+n.Int64())
	h.cache.Put(c.Request.Context(), "gp:captcha:"+uuid, code, 5*time.Minute)
	c.JSON(http.StatusOK, gin.H{
		"uuid": uuid,
		"code": code,
	})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var body struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		CaptchaUUID string `json:"captchaUuid"`
		CaptchaCode string `json:"captchaCode"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数错误"})
		return
	}
	username := strings.TrimSpace(body.Username)
	ctx := c.Request.Context()

	if strings.TrimSpace(body.CaptchaUUID) != "" {
		expected, ok := h.cache.Get(ctx, "gp:captcha:"+strings.TrimSpace(body.CaptchaUUID))
		if !ok || !strings.EqualFold(expected, strings.TrimSpace(body.CaptchaCode)) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "验证码错误或已过期"})
			return
		}
		h.cache.Delete(ctx, "gp:captcha:"+strings.TrimSpace(body.CaptchaUUID))
	}

	maxFail := h.db.GetConfigInt(ctx, h.cache, "max_login_failures", 5)
	if h.cache.GetLoginFailCount(ctx, username) >= maxFail {
		c.JSON(http.StatusLocked, gin.H{"error": "密码连续错误次数过多，请15分钟后再试"})
		return
	}

	p, err := h.db.FindPrincipalByUsernameOrEmail(ctx, username)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(p.User.PasswordHash), []byte(body.Password)) != nil {
		h.cache.RecordLoginFail(ctx, username)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "账号或密码错误"})
		return
	}
	if p.User.Status != 1 {
		c.JSON(http.StatusForbidden, gin.H{"error": "账号已被冻结"})
		return
	}
	if p.User.ExpireAt != nil && p.User.ExpireAt.Before(time.Now()) {
		c.JSON(http.StatusForbidden, gin.H{"error": "账号已过期"})
		return
	}

	h.cache.ClearLoginFail(ctx, username)
	h.cache.SetCachedPrincipal(p)
	token, err := h.jwt.GenerateToken(p.User.ID, p.User.Username)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成登录凭证失败"})
		return
	}
	uid := p.User.ID
	h.db.RecordAudit(ctx, &uid, p.User.Username, "LOGIN", "sys_user", "登录成功", c.ClientIP())

	c.JSON(http.StatusOK, gin.H{
		"token": token,
		"user":  h.buildUserInfo(c, p),
	})
}

func (h *AuthHandler) Register(c *gin.Context) {
	ctx := c.Request.Context()
	if !h.db.GetConfigBool(ctx, h.cache, "allow_register", true) {
		c.JSON(http.StatusForbidden, gin.H{"error": "系统当前已关闭公开注册"})
		return
	}
	var body struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Nickname string `json:"nickname"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数错误"})
		return
	}
	username := strings.TrimSpace(body.Username)
	email := strings.TrimSpace(body.Email)
	nickname := strings.TrimSpace(body.Nickname)
	if nickname == "" {
		nickname = username
	}
	if len(username) < 3 || len(body.Password) < 6 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名至少3位，密码至少6位"})
		return
	}
	if exists, _ := h.db.ExistsUsername(ctx, username); exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名已存在"})
		return
	}
	if email != "" {
		if exists, _ := h.db.ExistsEmail(ctx, email); exists {
			c.JSON(http.StatusBadRequest, gin.H{"error": "邮箱已被注册"})
			return
		}
	}
	defaultQuota := h.db.GetConfigInt(ctx, h.cache, "default_daily_quota", 100)
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码加密失败"})
		return
	}
	uid, err := h.db.CreateUser(ctx, username, email, nickname, string(hash), defaultQuota, "*", "user")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	h.db.RecordAudit(ctx, &uid, username, "REGISTER", "sys_user", "新用户注册", c.ClientIP())
	c.JSON(http.StatusOK, gin.H{"message": "注册成功，请登录"})
}

func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var body struct {
		Email       string `json:"email"`
		NewPassword string `json:"newPassword"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数错误"})
		return
	}
	email := strings.TrimSpace(body.Email)
	if email == "" || len(body.NewPassword) < 6 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供有效邮箱与至少6位新密码"})
		return
	}
	ctx := c.Request.Context()
	u, err := h.db.FindUserByEmail(ctx, email)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "未找到该邮箱对应的账号"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码加密失败"})
		return
	}
	if err := h.db.UpdatePasswordHash(ctx, u.ID, string(hash)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码更新失败"})
		return
	}
	h.cache.InvalidateAllPrincipals()
	c.JSON(http.StatusOK, gin.H{"message": "密码重置成功"})
}

func (h *AuthHandler) Me(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	c.JSON(http.StatusOK, h.buildUserInfo(c, p))
}

func (h *AuthHandler) buildUserInfo(c *gin.Context, p *model.UserPrincipal) gin.H {
	roles := p.RoleCodes
	if roles == nil {
		roles = []string{}
	}
	perms := p.Permissions
	if perms == nil {
		perms = []string{}
	}
	menus := p.Menus
	if menus == nil {
		menus = []model.SysMenu{}
	}
	return gin.H{
		"id":               p.User.ID,
		"username":         p.User.Username,
		"email":            p.User.Email,
		"nickname":         p.User.Nickname,
		"dailyQuota":       p.User.DailyQuota,
		"usedQuotaToday":   h.cache.GetUsedQuotaToday(c.Request.Context(), p.User.ID),
		"allowedCountries": p.User.AllowedCountries,
		"apiKey":           p.User.ApiKey,
		"roles":            roles,
		"permissions":      perms,
		"menus":            menus,
	}
}

func (h *AuthHandler) GetProfile(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	ctx := c.Request.Context()
	c.JSON(http.StatusOK, gin.H{
		"username":         p.User.Username,
		"email":            p.User.Email,
		"nickname":         p.User.Nickname,
		"dailyQuota":       p.User.DailyQuota,
		"usedQuotaToday":   h.cache.GetUsedQuotaToday(ctx, p.User.ID),
		"totalQueries":     h.db.CountSnapshotsByUser(ctx, p.User.ID),
		"allowedCountries": p.User.AllowedCountries,
		"apiKey":           p.User.ApiKey,
	})
}

func (h *AuthHandler) UpdateProfile(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	var body map[string]string
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数错误"})
		return
	}
	var nickPtr, emailPtr *string
	if v, ok := body["nickname"]; ok {
		nickPtr = &v
	}
	if v, ok := body["email"]; ok {
		emailPtr = &v
	}
	if err := h.db.UpdateProfile(c.Request.Context(), p.User.ID, nickPtr, emailPtr); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "更新失败: " + err.Error()})
		return
	}
	h.cache.InvalidateAllPrincipals()
	c.JSON(http.StatusOK, gin.H{"message": "个人资料已更新"})
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	var body struct {
		OldPassword string `json:"oldPassword"`
		NewPassword string `json:"newPassword"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数错误"})
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(p.User.PasswordHash), []byte(body.OldPassword)) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "原密码不正确"})
		return
	}
	if len(body.NewPassword) < 6 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "新密码至少6位"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加密失败"})
		return
	}
	if err := h.db.UpdatePasswordHash(c.Request.Context(), p.User.ID, string(hash)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新失败"})
		return
	}
	h.cache.InvalidateAllPrincipals()
	c.JSON(http.StatusOK, gin.H{"message": "密码修改成功"})
}

func (h *AuthHandler) ResetAPIKey(c *gin.Context) {
	p := security.CurrentPrincipal(c)
	newKey, err := h.db.ResetAPIKey(c.Request.Context(), p.User.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "重置失败"})
		return
	}
	h.cache.InvalidateAllPrincipals()
	c.JSON(http.StatusOK, gin.H{"apiKey": newKey})
}
