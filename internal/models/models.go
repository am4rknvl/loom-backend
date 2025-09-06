package models

import (
	"database/sql/driver"
	"encoding/json"
	"net"
	"time"

	"github.com/google/uuid"
)

// JSONB type for PostgreSQL JSONB fields
type JSONB map[string]interface{}

func (j JSONB) Value() (driver.Value, error) {
	return json.Marshal(j)
}

func (j *JSONB) Scan(value interface{}) error {
	if value == nil {
		*j = make(JSONB)
		return nil
	}
	
	switch v := value.(type) {
	case []byte:
		return json.Unmarshal(v, j)
	case string:
		return json.Unmarshal([]byte(v), j)
	}
	return nil
}

// Users & Auth
type User struct {
	ID            uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Role          string    `json:"role" gorm:"type:text;check:role IN ('viewer','creator','admin');not null;default:'viewer'"`
	Email         string    `json:"email" gorm:"type:citext;uniqueIndex;not null"`
	EmailVerified bool      `json:"email_verified" gorm:"default:false"`
	Username      string    `json:"username" gorm:"type:citext;uniqueIndex;not null"`
	PasswordHash  string    `json:"-" gorm:"column:password_hash;not null"`
	AvatarURL     *string   `json:"avatar_url,omitempty" gorm:"column:avatar_url"`
	Bio           *string   `json:"bio,omitempty"`
	Socials       JSONB     `json:"socials" gorm:"type:jsonb;default:'{}'"`
	CreatedAt     time.Time `json:"created_at" gorm:"default:now()"`
	UpdatedAt     time.Time `json:"updated_at" gorm:"default:now()"`

	// Relationships
	Sessions      []Session      `json:"-" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
	Channel       *Channel       `json:"channel,omitempty" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
	Wallet        *Wallet        `json:"wallet,omitempty" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
	LedgerEntries []LedgerEntry  `json:"-" gorm:"foreignKey:UserID;constraint:OnDelete:SET NULL"`
	SentTips      []Tip          `json:"-" gorm:"foreignKey:FromUserID;constraint:OnDelete:SET NULL"`
	ReceivedTips  []Tip          `json:"-" gorm:"foreignKey:ToUserID;constraint:OnDelete:SET NULL"`
	Follows       []Follow       `json:"-" gorm:"foreignKey:FollowerID;constraint:OnDelete:CASCADE"`
	Notifications []Notification `json:"-" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
	Payouts       []Payout       `json:"-" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
	Reports       []Report       `json:"-" gorm:"foreignKey:ReporterID;constraint:OnDelete:SET NULL"`
}

type Session struct {
	ID               uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID           uuid.UUID `json:"user_id" gorm:"type:uuid;not null"`
	RefreshTokenHash string    `json:"-" gorm:"column:refresh_token_hash;not null"`
	UserAgent        *string   `json:"user_agent,omitempty"`
	IP               net.IP    `json:"ip,omitempty" gorm:"type:inet"`
	ExpiresAt        time.Time `json:"expires_at" gorm:"not null"`
	CreatedAt        time.Time `json:"created_at" gorm:"default:now()"`

	// Relationships
	User User `json:"-" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
}

// Creator Channel & Stream
type Channel struct {
	ID                uuid.UUID  `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID            uuid.UUID  `json:"user_id" gorm:"type:uuid;uniqueIndex;not null"`
	Title             *string    `json:"title,omitempty"`
	Category          *string    `json:"category,omitempty"`
	Tags              []string   `json:"tags" gorm:"type:text[]"`
	IsLive            bool       `json:"is_live" gorm:"default:false"`
	StreamKey         *string    `json:"-" gorm:"column:stream_key;uniqueIndex"`
	CurrentStreamID   *uuid.UUID `json:"current_stream_id,omitempty" gorm:"type:uuid"`
	FollowersCount    int        `json:"followers_count" gorm:"default:0"`
	CreatedAt         time.Time  `json:"created_at" gorm:"default:now()"`
	UpdatedAt         time.Time  `json:"updated_at" gorm:"default:now()"`

	// Relationships
	User          User     `json:"user" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
	Streams       []Stream `json:"streams,omitempty" gorm:"foreignKey:ChannelID;constraint:OnDelete:CASCADE"`
	CurrentStream *Stream  `json:"current_stream,omitempty" gorm:"foreignKey:CurrentStreamID"`
	Follows       []Follow `json:"follows,omitempty" gorm:"foreignKey:ChannelID;constraint:OnDelete:CASCADE"`
}

type Category struct {
	ID          uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	Name        string    `json:"name" gorm:"type:text;uniqueIndex;not null"`
	Description *string   `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"autoUpdateTime"`

	// Relationships
	Streams []Stream `json:"streams,omitempty" gorm:"foreignKey:CategoryID;constraint:OnDelete:SET NULL"`
}

type Stream struct {
	ID                  uuid.UUID  `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	ChannelID           uuid.UUID  `json:"channel_id" gorm:"type:uuid;not null"`
	CategoryID          *uuid.UUID `json:"category_id,omitempty" gorm:"type:uuid"`
	Title               *string    `json:"title,omitempty"`
	Description         *string    `json:"description,omitempty"`
	StartedAt           *time.Time `json:"started_at,omitempty"`
	EndedAt             *time.Time `json:"ended_at,omitempty"`
	Status              string     `json:"status" gorm:"type:text;check:status IN ('scheduled','live','ended','archiving','archived','banned');not null"`
	HLSURL              *string    `json:"hls_url,omitempty" gorm:"column:hls_url"`
	PreviewThumbnailURL *string    `json:"preview_thumbnail_url,omitempty" gorm:"column:preview_thumbnail_url"`
	ConcurrentViewers   int        `json:"concurrent_viewers" gorm:"default:0"`
	TotalViewers        int64      `json:"total_viewers" gorm:"default:0"`

	// Relationships
	Channel      Channel       `json:"channel" gorm:"foreignKey:ChannelID;constraint:OnDelete:CASCADE"`
	Category     *Category     `json:"category,omitempty" gorm:"foreignKey:CategoryID;constraint:OnDelete:SET NULL"`
	VOD          *VOD          `json:"vod,omitempty" gorm:"foreignKey:StreamID;constraint:OnDelete:CASCADE"`
	Tips         []Tip         `json:"tips,omitempty" gorm:"foreignKey:StreamID;constraint:OnDelete:SET NULL"`
	ChatMessages []ChatMessage `json:"chat_messages,omitempty" gorm:"foreignKey:StreamID;constraint:OnDelete:CASCADE"`
}

type VOD struct {
	ID              uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	StreamID        uuid.UUID `json:"stream_id" gorm:"type:uuid;uniqueIndex;not null"`
	Title           *string   `json:"title,omitempty"`
	Description     *string   `json:"description,omitempty"`
	DurationSeconds *int      `json:"duration_seconds,omitempty"`
	StorageKey      *string   `json:"storage_key,omitempty"`
	PlaybackURL     *string   `json:"playback_url,omitempty" gorm:"column:playback_url"`
	CreatedAt       time.Time `json:"created_at" gorm:"default:now()"`

	// Relationships
	Stream Stream `json:"stream" gorm:"foreignKey:StreamID;constraint:OnDelete:CASCADE"`
}

// Watch History
type WatchHistory struct {
	ID        uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID    uuid.UUID `json:"user_id" gorm:"type:uuid;not null"`
	StreamID  uuid.UUID `json:"stream_id" gorm:"type:uuid;not null"`
	CreatedAt time.Time `json:"created_at" gorm:"default:now()"`

	// Relationships
	User   User   `json:"user" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
	Stream Stream `json:"stream" gorm:"foreignKey:StreamID;constraint:OnDelete:CASCADE"`
}

// Follow & Notifications
type Follow struct {
	FollowerID uuid.UUID `json:"follower_id" gorm:"type:uuid;not null;primaryKey"`
	ChannelID  uuid.UUID `json:"channel_id" gorm:"type:uuid;not null;primaryKey"`
	CreatedAt  time.Time `json:"created_at" gorm:"default:now()"`

	// Relationships
	Follower User    `json:"follower" gorm:"foreignKey:FollowerID;constraint:OnDelete:CASCADE"`
	Channel  Channel `json:"channel" gorm:"foreignKey:ChannelID;constraint:OnDelete:CASCADE"`
}

type Notification struct {
	ID        uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID    uuid.UUID `json:"user_id" gorm:"type:uuid;not null"`
	Type      string    `json:"type"`
	Payload   JSONB     `json:"payload" gorm:"type:jsonb"`
	IsRead    bool      `json:"is_read" gorm:"default:false"`
	CreatedAt time.Time `json:"created_at" gorm:"default:now()"`

	// Relationships
	User User `json:"-" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
}

// Chat
type ChatMessage struct {
	ID        int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	StreamID  uuid.UUID  `json:"stream_id" gorm:"type:uuid;not null"`
	UserID    *uuid.UUID `json:"user_id,omitempty" gorm:"type:uuid"`
	Message   string     `json:"message"`
	IsDeleted bool       `json:"is_deleted" gorm:"default:false"`
	CreatedAt time.Time  `json:"created_at" gorm:"default:now()"`

	// Relationships
	Stream Stream `json:"-" gorm:"foreignKey:StreamID;constraint:OnDelete:CASCADE"`
	User   *User  `json:"user,omitempty" gorm:"foreignKey:UserID;constraint:OnDelete:SET NULL"`
}

type ChatModeration struct {
	ID           int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	StreamID     uuid.UUID  `json:"stream_id" gorm:"type:uuid;not null"`
	TargetUserID uuid.UUID  `json:"target_user_id" gorm:"type:uuid;not null"`
	Action       string     `json:"action" gorm:"type:text;check:action IN ('mute','ban','unban','delete_message')"`
	Reason       *string    `json:"reason,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	CreatedBy    *uuid.UUID `json:"created_by,omitempty" gorm:"type:uuid"`
	CreatedAt    time.Time  `json:"created_at" gorm:"default:now()"`

	// Relationships
	Stream     Stream `json:"-" gorm:"foreignKey:StreamID;constraint:OnDelete:CASCADE"`
	TargetUser User   `json:"target_user" gorm:"foreignKey:TargetUserID;constraint:OnDelete:CASCADE"`
	Creator    *User  `json:"creator,omitempty" gorm:"foreignKey:CreatedBy;constraint:OnDelete:SET NULL"`
}

// Wallet/Escrow & Payouts
type Wallet struct {
	UserID         uuid.UUID `json:"user_id" gorm:"type:uuid;primaryKey;not null"`
	AvailableCents int64     `json:"available_cents" gorm:"not null;default:0"`
	PendingCents   int64     `json:"pending_cents" gorm:"not null;default:0"`
	Currency       string    `json:"currency" gorm:"not null;default:'ETB'"`

	// Relationships
	User User `json:"-" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
}

type LedgerEntry struct {
	ID                  int64      `json:"id" gorm:"primaryKey;autoIncrement"`
	UserID              *uuid.UUID `json:"user_id,omitempty" gorm:"type:uuid"`
	CounterpartyUserID  *uuid.UUID `json:"counterparty_user_id,omitempty" gorm:"type:uuid"`
	Type                string     `json:"type" gorm:"type:text;check:type IN ('tip_escrow','tip_release','commission','refund','payout_request','payout','payout_reject')"`
	AmountCents         int64      `json:"amount_cents" gorm:"not null"`
	Currency            string     `json:"currency" gorm:"not null;default:'ETB'"`
	ReferenceID         *uuid.UUID `json:"reference_id,omitempty" gorm:"type:uuid"`
	Metadata            JSONB      `json:"metadata" gorm:"type:jsonb;default:'{}'"`
	CreatedAt           time.Time  `json:"created_at" gorm:"default:now()"`

	// Relationships
	User             *User `json:"-" gorm:"foreignKey:UserID;constraint:OnDelete:SET NULL"`
	CounterpartyUser *User `json:"-" gorm:"foreignKey:CounterpartyUserID;constraint:OnDelete:SET NULL"`
}

type Tip struct {
	ID              uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	StreamID        *uuid.UUID `json:"stream_id,omitempty" gorm:"type:uuid"`
	FromUserID      *uuid.UUID `json:"from_user_id,omitempty" gorm:"type:uuid"`
	ToUserID        *uuid.UUID `json:"to_user_id,omitempty" gorm:"type:uuid"`
	AmountCents     int64     `json:"amount_cents" gorm:"not null"`
	Currency        string    `json:"currency" gorm:"not null;default:'ETB'"`
	Status          string    `json:"status" gorm:"type:text;check:status IN ('initiated','authorized','captured','released','refunded','failed');not null"`
	CommissionBPS   int       `json:"commission_bps" gorm:"not null;default:1000"` // 10% = 1000 bps
	Gateway         *string   `json:"gateway,omitempty"`
	GatewayTxnID    *string   `json:"gateway_txn_id,omitempty" gorm:"column:gateway_txn_id"`
	IdempotencyKey  *string   `json:"idempotency_key,omitempty" gorm:"uniqueIndex"`
	CreatedAt       time.Time `json:"created_at" gorm:"default:now()"`
	UpdatedAt       time.Time `json:"updated_at" gorm:"default:now()"`

	// Relationships
	Stream   *Stream `json:"stream,omitempty" gorm:"foreignKey:StreamID;constraint:OnDelete:SET NULL"`
	FromUser *User   `json:"from_user,omitempty" gorm:"foreignKey:FromUserID;constraint:OnDelete:SET NULL"`
	ToUser   *User   `json:"to_user,omitempty" gorm:"foreignKey:ToUserID;constraint:OnDelete:SET NULL"`
}

type Payout struct {
	ID          uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID      uuid.UUID `json:"user_id" gorm:"type:uuid;not null"`
	AmountCents int64     `json:"amount_cents" gorm:"not null"`
	Currency    string    `json:"currency" gorm:"not null;default:'ETB'"`
	Status      string    `json:"status" gorm:"type:text;check:status IN ('requested','approved','paid','rejected');not null"`
	Destination JSONB     `json:"destination" gorm:"type:jsonb"` // mobile money account info, etc.
	ReviewedBy  *uuid.UUID `json:"reviewed_by,omitempty" gorm:"type:uuid"`
	CreatedAt   time.Time `json:"created_at" gorm:"default:now()"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"default:now()"`

	// Relationships
	User     User  `json:"-" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
	Reviewer *User `json:"reviewer,omitempty" gorm:"foreignKey:ReviewedBy"`
}

// Reports/Abuse
type Report struct {
	ID         uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	ReporterID *uuid.UUID `json:"reporter_id,omitempty" gorm:"type:uuid"`
	TargetType string    `json:"target_type" gorm:"type:text;check:target_type IN ('user','stream','message')"`
	TargetID   uuid.UUID `json:"target_id" gorm:"type:uuid"`
	Reason     *string   `json:"reason,omitempty"`
	Status     string    `json:"status" gorm:"type:text;check:status IN ('open','reviewing','resolved','rejected');default:'open'"`
	CreatedAt  time.Time `json:"created_at" gorm:"default:now()"`
	UpdatedAt  time.Time `json:"updated_at" gorm:"default:now()"`

	// Relationships
	Reporter *User `json:"reporter,omitempty" gorm:"foreignKey:ReporterID;constraint:OnDelete:SET NULL"`
}


// Request/Response DTOs
type RegisterRequest struct {
	Username string `json:"username" binding:"required,min=3,max=20"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type UpdateProfileRequest struct {
	AvatarURL *string `json:"avatar_url,omitempty"`
	Bio       *string `json:"bio,omitempty"`
}

type CreateChannelRequest struct {
	Title    *string  `json:"title,omitempty"`
	Category *string  `json:"category,omitempty"`
	Tags     []string `json:"tags,omitempty"`
}

type CreateStreamRequest struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
}

type CreateTipRequest struct {
	StreamID       *uuid.UUID `json:"stream_id,omitempty"`
	ToUserID       uuid.UUID  `json:"to_user_id" binding:"required"`
	AmountCents    int64      `json:"amount_cents" binding:"required,min=1"`
	IdempotencyKey string     `json:"idempotency_key" binding:"required"`
}

type CreatePayoutRequest struct {
	AmountCents int64 `json:"amount_cents" binding:"required,min=1000"` // Minimum 10.00 ETB
	Destination JSONB `json:"destination" binding:"required"`
}

type UpdateStreamRequest struct {
	Title       *string    `json:"title,omitempty"`
	Description *string    `json:"description,omitempty"`
	CategoryID  *uuid.UUID `json:"category_id,omitempty"`
}

type AuthResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	User         User   `json:"user"`
	ExpiresIn    int    `json:"expires_in"` // seconds
}

type APIResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Message string      `json:"message,omitempty"`
	Error   string      `json:"error,omitempty"`
}

type PaginatedResponse struct {
	Data       interface{} `json:"data"`
	Total      int64       `json:"total"`
	Page       int         `json:"page"`
	Limit      int         `json:"limit"`
	TotalPages int         `json:"totalPages"`
}
