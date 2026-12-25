package gui

import (
	"errors"
	"strings"

	"github.com/yetone/magpie/internal/provider"
)

type RelayKind string

const (
	RelayKindSub2API RelayKind = "sub2api"
	RelayKindNewAPI  RelayKind = "new-api"
	RelayKindOneAPI  RelayKind = "one-api"
	RelayKindVeloera RelayKind = "veloera"
	RelayKindOneHub  RelayKind = "one-hub"
	RelayKindDoneHub RelayKind = "done-hub"
	RelayKindUnknown RelayKind = "unknown"
)

const (
	defaultRelayQuotaUnit   = 500000
	defaultOneAPIHeaderName = "New-Api-User"
)

var (
	errRelayUnauthorized = errors.New("中转站登录已失效，请重新登录")
	allRelayKinds        = []RelayKind{
		RelayKindSub2API,
		RelayKindNewAPI,
		RelayKindOneAPI,
		RelayKindVeloera,
		RelayKindOneHub,
		RelayKindDoneHub,
	}
)

func normalizeRelayKind(raw string) RelayKind {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "sub2api", "sub2":
		return RelayKindSub2API
	case "new-api", "newapi", "new_api":
		return RelayKindNewAPI
	case "one-api", "oneapi", "one_api":
		return RelayKindOneAPI
	case "veloera":
		return RelayKindVeloera
	case "one-hub", "onehub", "one_hub":
		return RelayKindOneHub
	case "done-hub", "donehub", "done_hub":
		return RelayKindDoneHub
	default:
		return RelayKindUnknown
	}
}

func relayKindLabel(k RelayKind) string {
	switch k {
	case RelayKindSub2API:
		return "Sub2API"
	case RelayKindNewAPI:
		return "New API"
	case RelayKindOneAPI:
		return "One API"
	case RelayKindVeloera:
		return "Veloera"
	case RelayKindOneHub:
		return "One Hub"
	case RelayKindDoneHub:
		return "Done Hub"
	default:
		return "未知面板"
	}
}

func isOneAPIFamily(k RelayKind) bool {
	switch k {
	case RelayKindNewAPI, RelayKindOneAPI, RelayKindVeloera, RelayKindOneHub, RelayKindDoneHub:
		return true
	default:
		return false
	}
}

type RelaySite struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	BaseURL             string    `json:"baseUrl"`
	Kind                RelayKind `json:"kind"`
	KindLabel           string    `json:"kindLabel,omitempty"`
	DetectedBy          string    `json:"detectedBy,omitempty"`
	QuotaPerUnit        int64     `json:"quotaPerUnit,omitempty"`
	AuthHeader          string    `json:"authHeader,omitempty"`
	AuthUserID          string    `json:"authUserId,omitempty"`
	RechargeURL         string    `json:"rechargeUrl,omitempty"`
	CheckinSupported    bool      `json:"checkinSupported,omitempty"`
	Pinned              bool      `json:"pinned,omitempty"`
	SortOrder           int       `json:"sortOrder,omitempty"`
	AutoCheckin         bool      `json:"autoCheckin,omitempty"`
	LastAutoCheckinDate string    `json:"lastAutoCheckinDate,omitempty"`
	LoggedIn            bool      `json:"loggedIn,omitempty"`
	AuthMode            string    `json:"authMode,omitempty"` // "token" | "cookie" | "both"
	CreatedAt           int64     `json:"createdAt,omitempty"`
}

// RelayAuth stores site credentials strictly on disk (0600); never sent to frontend.
type RelayAuth struct {
	Token   string `json:"token,omitempty"`
	Cookies string `json:"cookies,omitempty"`
	UserID  string `json:"userId,omitempty"`
}

func (a RelayAuth) hasCred() bool {
	return strings.TrimSpace(a.Token) != "" || strings.TrimSpace(a.Cookies) != ""
}

func (a RelayAuth) mode() string {
	hasTok := strings.TrimSpace(a.Token) != ""
	hasCk := strings.TrimSpace(a.Cookies) != ""
	switch {
	case hasTok && hasCk:
		return "both"
	case hasTok:
		return "token"
	case hasCk:
		return "cookie"
	default:
		return ""
	}
}

type RelayDetectResult struct {
	BaseURL          string      `json:"baseUrl"`
	Kind             RelayKind   `json:"kind"`
	KindLabel        string      `json:"kindLabel"`
	DetectedBy       string      `json:"detectedBy"`
	SystemName       string      `json:"systemName,omitempty"`
	Version          string      `json:"version,omitempty"`
	QuotaPerUnit     int64       `json:"quotaPerUnit"`
	AuthHeader       string      `json:"authHeader,omitempty"`
	RechargeURL      string      `json:"rechargeUrl,omitempty"`
	CheckinSupported bool        `json:"checkinSupported"`
	Candidates       []RelayKind `json:"candidates,omitempty"`
}

type RelayCheckinStatus struct {
	Supported bool     `json:"supported"`
	CheckedIn bool     `json:"checkedIn"`
	Quota     *float64 `json:"quota,omitempty"`
	Message   string   `json:"message,omitempty"`
}

type RelayProfile struct {
	Username    string              `json:"username,omitempty"`
	UserID      string              `json:"userId,omitempty"`
	Email       string              `json:"email,omitempty"`
	AvatarURL   string              `json:"avatarUrl,omitempty"`
	Balance     *float64            `json:"balance,omitempty"`
	UsedQuota   *float64            `json:"usedQuota,omitempty"`
	Concurrency *uint64             `json:"concurrency,omitempty"`
	Group       string              `json:"group,omitempty"`
	CreatedAt   string              `json:"createdAt,omitempty"`
	Checkin     *RelayCheckinStatus `json:"checkin,omitempty"`
}

type RelayCatalogModel struct {
	Name            string   `json:"name"`
	Platform        string   `json:"platform,omitempty"`
	Hints           []string `json:"hints,omitempty"`
	QuotaType       *int     `json:"quotaType,omitempty"`
	ModelRatio      *float64 `json:"modelRatio,omitempty"`
	CompletionRatio *float64 `json:"completionRatio,omitempty"`
	ModelPrice      *float64 `json:"modelPrice,omitempty"`
}

type RelayCatalogGroup struct {
	ID          uint64              `json:"id"`
	Key         string              `json:"key,omitempty"`
	Name        string              `json:"name"`
	Platform    string              `json:"platform"`
	Ratio       *float64            `json:"ratio,omitempty"`
	Description string              `json:"description,omitempty"`
	Models      []RelayCatalogModel `json:"models"`
}

type RelayKeyProviderRef struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Models       []string `json:"models,omitempty"`
	ActiveAgents []string `json:"activeAgents,omitempty"`
}

type RelayAPIKey struct {
	ID             *uint64               `json:"id,omitempty"`
	Name           string                `json:"name"`
	Key            string                `json:"key"`
	Masked         bool                  `json:"masked,omitempty"`
	GroupID        *uint64               `json:"groupId,omitempty"`
	GroupName      string                `json:"groupName,omitempty"`
	Status         string                `json:"status,omitempty"`
	RemainQuota    *float64              `json:"remainQuota,omitempty"`
	UsedQuota      *float64              `json:"usedQuota,omitempty"`
	UnlimitedQuota *bool                 `json:"unlimitedQuota,omitempty"`
	ExpiredTime    *int64                `json:"expiredTime,omitempty"`
	CreatedAt      string                `json:"createdAt,omitempty"`
	Providers      []RelayKeyProviderRef `json:"providers,omitempty"`
}

type RelayCreateKeyReq struct {
	GroupID  uint64
	GroupKey string
	Model    string
	Name     string
}

type RelayUpdateKeyReq struct {
	ID             uint64
	Name           *string
	Status         *string // "active" | "disabled"
	UnlimitedQuota *bool
	RemainQuotaUSD *float64
	ExpiredTime    *int64 // -1 = never, >0 = unix seconds
}

type RelayPasteLoginResult struct {
	Token        string `json:"-"`
	Cookies      string `json:"-"`
	UserID       string `json:"userId,omitempty"`
	DetectedMode string `json:"detectedMode"`
	Summary      string `json:"summary"`
}

type RelaySiteOverview struct {
	SiteID    string              `json:"siteId"`
	Name      string              `json:"name"`
	Kind      RelayKind           `json:"kind"`
	LoggedIn  bool                `json:"loggedIn"`
	Expired   bool                `json:"expired,omitempty"`
	Reachable *bool               `json:"reachable,omitempty"`
	LatencyMs int64               `json:"latencyMs,omitempty"`
	Balance   *float64            `json:"balance,omitempty"`
	UsedQuota *float64            `json:"usedQuota,omitempty"`
	Checkin   *RelayCheckinStatus `json:"checkin,omitempty"`
	Error     string              `json:"error,omitempty"`
}

type RelayOverviewResult struct {
	Sites         []RelaySiteOverview `json:"sites"`
	TotalBalance  float64             `json:"totalBalance"`
	TotalUsed     float64             `json:"totalUsed"`
	LoggedInCount int                 `json:"loggedInCount"`
	CheckinDone   int                 `json:"checkinDone"`
	CheckinTotal  int                 `json:"checkinTotal"`
	CheckedAt     int64               `json:"checkedAt"`
}

type RelayCheckinAllItem struct {
	SiteID    string   `json:"siteId"`
	Name      string   `json:"name"`
	Status    string   `json:"status"` // "ok" | "already" | "skipped" | "error"
	Quota     *float64 `json:"quota,omitempty"`
	Message   string   `json:"message,omitempty"`
	Error     string   `json:"error,omitempty"`
	AutoSaved bool     `json:"autoSaved,omitempty"`
}

type RelayKeyTestReq struct {
	SiteID   string `json:"siteId"`
	ID       uint64 `json:"id"`
	Key      string `json:"key"`
	Platform string `json:"platform"`
	Model    string `json:"model"`
	Deep     bool   `json:"deep"`
}

type RelayKeyTestResult struct {
	OK        bool   `json:"ok"`
	Status    int    `json:"status,omitempty"`
	LatencyMs int64  `json:"latencyMs"`
	Model     string `json:"model,omitempty"`
	Message   string `json:"message"`
}

type RelaySiteExportItem struct {
	Name             string    `json:"name"`
	BaseURL          string    `json:"baseUrl"`
	Kind             RelayKind `json:"kind"`
	QuotaPerUnit     int64     `json:"quotaPerUnit,omitempty"`
	AuthHeader       string    `json:"authHeader,omitempty"`
	RechargeURL      string    `json:"rechargeUrl,omitempty"`
	CheckinSupported bool      `json:"checkinSupported,omitempty"`
	Pinned           bool      `json:"pinned,omitempty"`
	SortOrder        int       `json:"sortOrder,omitempty"`
	AutoCheckin      bool      `json:"autoCheckin,omitempty"`
}

type RelaySiteExportBundle struct {
	Version    int                   `json:"version"`
	ExportedAt string                `json:"exportedAt"`
	Sites      []RelaySiteExportItem `json:"sites"`
}

type RelaySiteImportResult struct {
	Added   int         `json:"added"`
	Updated int         `json:"updated"`
	Skipped int         `json:"skipped"`
	Errors  []string    `json:"errors,omitempty"`
	Sites   []RelaySite `json:"sites"`
}

type RelayAddedRecord struct {
	ID           string   `json:"id"`
	SiteID       string   `json:"siteId,omitempty"`
	SiteName     string   `json:"siteName,omitempty"`
	ProviderID   string   `json:"providerId"`
	ProviderName string   `json:"providerName"`
	Model        string   `json:"model"`
	GroupName    string   `json:"groupName,omitempty"`
	Platform     string   `json:"platform,omitempty"`
	Agents       []string `json:"agents,omitempty"`
	ActiveAgents []string `json:"activeAgents,omitempty"`
	CreatedAt    int64    `json:"createdAt"`
}

type RelayAdapter interface {
	FetchProfile(site RelaySite, auth RelayAuth) (*RelayProfile, error)
	FetchCatalog(site RelaySite, auth RelayAuth) ([]RelayCatalogGroup, error)
	ListKeys(site RelaySite, auth RelayAuth) ([]RelayAPIKey, error)
	RevealKey(site RelaySite, auth RelayAuth, id uint64) (string, error)
	CreateKey(site RelaySite, auth RelayAuth, req RelayCreateKeyReq) (string, error)
	RenameKey(site RelaySite, auth RelayAuth, id uint64, name string) error
	UpdateKey(site RelaySite, auth RelayAuth, req RelayUpdateKeyReq) error
	DeleteKey(site RelaySite, auth RelayAuth, id uint64) error
	Checkin(site RelaySite, auth RelayAuth) (*RelayCheckinStatus, error)
	ProviderConfig(site RelaySite, auth RelayAuth, key, name, groupName, platform, model string) provider.Provider
}

func relayAdapterFor(kind RelayKind) (RelayAdapter, error) {
	switch kind {
	case RelayKindSub2API:
		return sub2APIAdapter{}, nil
	case RelayKindNewAPI, RelayKindOneAPI, RelayKindVeloera, RelayKindOneHub, RelayKindDoneHub:
		return oneAPIAdapter{kind: kind}, nil
	default:
		return nil, errors.New("暂不支持该面板类型，请重新选择")
	}
}
