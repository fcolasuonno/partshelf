package domain

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid input")
)

var ValidItemTypes = map[string]bool{
	"electronic": true,
	"tool":       true,
	"consumable": true,
	"hardware":   true,
	"other":      true,
}

var ValidInstanceStatuses = map[string]bool{
	"in_stock": true,
	"in_use":   true,
	"faulty":   true,
	"retired":  true,
}

var ValidProjectStatuses = map[string]bool{
	"idea":       true,
	"active":     true,
	"deployed":   true,
	"dismantled": true,
	"archived":   true,
}

type Location struct {
	ID        int64     `json:"id"`
	ParentID  *int64    `json:"parent_id,omitempty"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	FullPath  string    `json:"full_path"`
	Notes     string    `json:"notes"`
	ItemCount int       `json:"item_count,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Category struct {
	ID        int64     `json:"id"`
	ParentID  *int64    `json:"parent_id,omitempty"`
	Name      string    `json:"name"`
	FullPath  string    `json:"full_path"`
	ItemCount int       `json:"item_count,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Item struct {
	ID           int64     `json:"id"`
	Code         string    `json:"code"`
	SKUOrMPN     string    `json:"sku_or_mpn"`
	Name         string    `json:"name"`
	ItemType     string    `json:"item_type"`
	CategoryID   *int64    `json:"category_id,omitempty"`
	LocationID   *int64    `json:"location_id,omitempty"`
	Quantity     float64   `json:"quantity"`
	Unit         string    `json:"unit"`
	MinQuantity  float64   `json:"min_quantity"`
	UnitCost     *float64  `json:"unit_cost,omitempty"`
	Currency     string    `json:"currency"`
	PurchaseURL  string    `json:"purchase_url"`
	Supplier     string    `json:"supplier"`
	Notes        string    `json:"notes"`
	SpecsJSON    string    `json:"specs_json"`
	PinoutJSON   *string   `json:"pinout_json,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	// Hydrated fields
	CategoryPath string   `json:"category_path,omitempty"`
	LocationCode string   `json:"location_code,omitempty"`
	LocationPath string   `json:"location_path,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	PrimaryThumb string   `json:"primary_thumb,omitempty"`
}

func (i *Item) Validate() error {
	if strings.TrimSpace(i.Name) == "" {
		return errors.New("item name is required")
	}
	if i.ItemType == "" {
		i.ItemType = "electronic"
	}
	if !ValidItemTypes[i.ItemType] {
		return errors.New("invalid item_type")
	}
	if i.Unit == "" {
		i.Unit = "pcs"
	}
	if i.Currency == "" {
		i.Currency = "GBP"
	}
	if strings.TrimSpace(i.SpecsJSON) == "" {
		i.SpecsJSON = "{}"
	}
	return nil
}

type ItemFilter struct {
	Query        string `json:"query"`
	CategoryID   *int64 `json:"category_id"`
	Category     string `json:"category"`
	LocationID   *int64 `json:"location_id"`
	LocationCode string `json:"location_code"`
	ItemType     string `json:"item_type"`
	Tag          string `json:"tag"`
	LowStockOnly bool   `json:"low_stock_only"`
	Limit        int    `json:"limit"`
	Offset       int    `json:"offset"`
}

type ItemInstance struct {
	ID            int64     `json:"id"`
	ItemID        int64     `json:"item_id"`
	InstanceCode  string    `json:"instance_code"`
	Label         string    `json:"label"`
	Status        string    `json:"status"`
	LocationID    *int64    `json:"location_id,omitempty"`
	ProjectID     *int64    `json:"project_id,omitempty"`
	BoardInfoJSON string    `json:"board_info_json"`
	Notes         string    `json:"notes"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`

	// Hydrated
	ItemCode     string `json:"item_code,omitempty"`
	ItemName     string `json:"item_name,omitempty"`
	LocationCode string `json:"location_code,omitempty"`
	ProjectCode  string `json:"project_code,omitempty"`
	ProjectName  string `json:"project_name,omitempty"`
}

type Tag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Project struct {
	ID        int64     `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	Notes     string    `json:"notes"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	ItemCount int `json:"item_count,omitempty"`
}

type ProjectItem struct {
	ID           int64     `json:"id"`
	ProjectID    int64     `json:"project_id"`
	ItemID       int64     `json:"item_id"`
	InstanceID   *int64    `json:"instance_id,omitempty"`
	QuantityUsed float64   `json:"quantity_used"`
	Reusable     bool      `json:"reusable"`
	Status       string    `json:"status"`
	PinMapJSON   string    `json:"pin_map_json"`
	Notes        string    `json:"notes"`
	CreatedAt    time.Time `json:"created_at"`

	// Hydrated
	ProjectCode  string  `json:"project_code,omitempty"`
	ProjectName  string  `json:"project_name,omitempty"`
	ItemCode     string  `json:"item_code,omitempty"`
	ItemName     string  `json:"item_name,omitempty"`
	ItemUnit     string  `json:"item_unit,omitempty"`
	PinoutJSON   *string `json:"pinout_json,omitempty"`
	InstanceCode string  `json:"instance_code,omitempty"`
}

type Attachment struct {
	ID         int64     `json:"id"`
	EntityType string    `json:"entity_type"`
	EntityID   int64     `json:"entity_id"`
	Kind       string    `json:"kind"`
	Filename   string    `json:"filename"`
	RelPath    string    `json:"rel_path"`
	ThumbPath  string    `json:"thumb_path"`
	MimeType   string    `json:"mime_type"`
	IsPrimary  bool      `json:"is_primary"`
	CreatedAt  time.Time `json:"created_at"`
}

type StockLedgerEntry struct {
	ID         int64     `json:"id"`
	ItemID     int64     `json:"item_id"`
	InstanceID *int64    `json:"instance_id,omitempty"`
	Delta      float64   `json:"delta"`
	Reason     string    `json:"reason"`
	RefID      *int64    `json:"ref_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type PinDefinition struct {
	Pin       string   `json:"pin"`
	Side      string   `json:"side"`
	Index     int      `json:"index"`
	Functions []string `json:"functions"`
	Strapping bool     `json:"strapping,omitempty"`
	Reserved  bool     `json:"reserved,omitempty"`
	Warning   string   `json:"warning,omitempty"`
	Pull      string   `json:"pull,omitempty"`
}

type PinoutDefinition struct {
	BoardName string          `json:"board_name"`
	Layout    string          `json:"layout"`
	Pins      []PinDefinition `json:"pins"`
}

type PinConflict struct {
	Pin      string `json:"pin"`
	Severity string `json:"severity"` // "warning" | "error"
	Message  string `json:"message"`
	Target   string `json:"target"`
}

type ScanTarget struct {
	Kind       string // "location", "item", "instance"
	LocationID int64
	ItemID     int64
	InstanceID int64
}
