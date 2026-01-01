package models

import (
	"time"

	"github.com/google/uuid"
)

//
// Chat / Messaging models
// - ChatThread groups messages between a supplier and a consumer
// - Message stores a single chat message (text/file/audio/system)
// - DTOs for sending messages, listing, and marking read receipts
//

// MessageType values
const (
	MessageTypeText  = "text"
	MessageTypeFile  = "file"
	MessageTypeAudio = "audio"
	MessageTypeSystem = "system"
)

// ChatThread represents a conversation between a supplier and a consumer.
type ChatThread struct {
	ID           uuid.UUID  `json:"id" db:"id"`
	SupplierID   uuid.UUID  `json:"supplier_id" db:"supplier_id"`
	ConsumerID   uuid.UUID  `json:"consumer_id" db:"consumer_id"`
	LastMessageAt *time.Time `json:"last_message_at,omitempty" db:"last_message_at"`
	CreatedAt    time.Time   `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at" db:"updated_at"`
	IsDeleted    bool        `json:"is_deleted" db:"is_deleted"`
	DeletedAt    *time.Time  `json:"deleted_at,omitempty" db:"deleted_at"`
}

// Message represents a single chat message inside a thread.
type Message struct {
	ID           uuid.UUID  `json:"id" db:"id"`
	ThreadID     uuid.UUID  `json:"thread_id" db:"thread_id"`
	SenderID     uuid.UUID  `json:"sender_id" db:"sender_id"`
	SenderRole   string     `json:"sender_role" db:"sender_role"` // supplier_owner, supplier_manager, supplier_sales, consumer
	SupplierID   uuid.UUID  `json:"supplier_id" db:"supplier_id"`
	ConsumerID   uuid.UUID  `json:"consumer_id" db:"consumer_id"`
	MessageType  string     `json:"message_type" db:"message_type"`
	Content      string     `json:"content" db:"content"`       // text content for text messages
	FileURL      string     `json:"file_url" db:"file_url"`     // for file-type messages (or cloud URL)
	AudioURL     string     `json:"audio_url" db:"audio_url"`   // for audio messages if stored separately
	IsRead       bool       `json:"is_read" db:"is_read"`
	ReadAt       *time.Time `json:"read_at,omitempty" db:"read_at"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at" db:"updated_at"`
	IsDeleted    bool       `json:"is_deleted" db:"is_deleted"`
	DeletedAt    *time.Time `json:"deleted_at,omitempty" db:"deleted_at"`
}

//
// DTOs / Requests
//

// SendMessageRequest is payload for sending a message
type SendMessageRequest struct {
	MessageType string  `json:"message_type"`           // text|file|audio
	Content     *string `json:"content,omitempty"`      // text content (for text)
	FileURL     *string `json:"file_url,omitempty"`     // file URL returned by upload endpoint
	AudioURL    *string `json:"audio_url,omitempty"`    // audio URL
}

// ListMessagesParams for pagination/filtering when fetching history
type ListMessagesParams struct {
	ThreadID string `json:"thread_id"`    // optional if using supplier+consumer pair endpoints
	Page     int    `json:"page,omitempty"`
	PageSize int    `json:"page_size,omitempty"`
	BeforeID *uuid.UUID `json:"before_id,omitempty"` // cursor-style pagination
}

// MarkReadRequest marks messages up to UpToMessageID as read for the caller
type MarkReadRequest struct {
	UpToMessageID uuid.UUID `json:"up_to_message_id"`
}

//
// Responses
//

// ThreadWithMessages is helpful when returning a conversation with recent messages
type ThreadWithMessages struct {
	Thread   ChatThread `json:"thread"`
	Messages []Message  `json:"messages"`
}
