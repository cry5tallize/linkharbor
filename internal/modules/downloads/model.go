// Package downloads owns note tasks, ordered items and download policy.
package downloads

import (
	"context"
	"errors"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

type State int8
type ListGroup int8

const (
	GroupAll          ListGroup = 0
	GroupPending      ListGroup = 1
	GroupActive       ListGroup = 2
	GroupPaused       ListGroup = 3
	GroupAttention    ListGroup = 4
	GroupOngoing      ListGroup = 5
	GroupFinished     ListGroup = 6
	GroupTransferring ListGroup = 7
	GroupWaiting      ListGroup = 8
	GroupEnded        ListGroup = 9
)

type BatchAction int8

const (
	ActionPause  BatchAction = 1
	ActionResume BatchAction = 2
	ActionRetry  BatchAction = 3
	ActionDelete BatchAction = 4
)

type BatchCommand struct {
	DeleteFiles bool        `json:"delete_files,omitempty"`
	RequestID   string      `json:"request_id"`
	Action      BatchAction `json:"action"`
	TaskIDs     []string    `json:"task_ids"`
}
type CommandResult struct {
	DeletedFiles  int    `json:"deleted_files,omitempty"`
	RetainedFiles int    `json:"retained_files,omitempty"`
	ID            string `json:"id"`
	State         State  `json:"state"`
	Error         string `json:"error"`
}
type BatchResult struct {
	Items []CommandResult `json:"items"`
}

const (
	Unknown      State = 0
	Queued       State = 1
	Resolving    State = 2
	Running      State = 3
	Paused       State = 4
	WaitingRetry State = 5
	Succeeded    State = 6
	Partial      State = 7
	Failed       State = 8
	Canceled     State = 9
	Interrupted  State = 10
)

type ItemState int8

const (
	ItemUnknown      ItemState = 0
	ItemPending      ItemState = 1
	ItemRunning      ItemState = 2
	ItemPaused       ItemState = 3
	ItemWaitingRetry ItemState = 4
	ItemSucceeded    ItemState = 5
	ItemSkipped      ItemState = 6
	ItemFailed       ItemState = 7
	ItemCanceled     ItemState = 8
	ItemFinalizing   ItemState = 9
	ItemInterrupted  ItemState = 10
)

type MediaKind int8

const (
	MediaUnknown  MediaKind = 0
	MediaVideo    MediaKind = 1
	MediaImage    MediaKind = 2
	MediaMotion   MediaKind = 3
	MediaPretty   MediaKind = 4
	MediaText     MediaKind = 5
	MediaRaw      MediaKind = 6
	MediaManifest MediaKind = 7
)

type VideoMode int8

const (
	VideoDefault  VideoMode = 0
	VideoBest     VideoMode = 1
	VideoPerCodec VideoMode = 2
	VideoAll      VideoMode = 3
	VideoCustom   VideoMode = 4
)

type ImageMode int8

const (
	ImageDefault ImageMode = 0
	ImageBest    ImageMode = 1
	ImageAll     ImageMode = 2
	ImageScenes  ImageMode = 3
	ImageCustom  ImageMode = 4
)

type LiveMode int8

const (
	LiveDefault LiveMode = 0
	LiveBoth    LiveMode = 1
	LiveStatic  LiveMode = 2
	LiveMotion  LiveMode = 3
	LiveExclude LiveMode = 4
)

type HDRMode int8

const (
	HDRAny     HDRMode = 0
	HDROnly    HDRMode = 1
	HDRExclude HDRMode = 2
)

type VideoSelection struct {
	Mode         VideoMode `json:"mode"`
	CandidateIDs []string  `json:"candidate_ids"`
	CodecGroups  []string  `json:"codec_groups"`
	Containers   []string  `json:"containers"`
	MinLongEdge  int64     `json:"min_long_edge"`
	MaxLongEdge  int64     `json:"max_long_edge"`
	MaxShortEdge int64     `json:"max_short_edge"`
	Width        int64     `json:"width"`
	Height       int64     `json:"height"`
	MinFPS       float64   `json:"min_fps"`
	MaxFPS       float64   `json:"max_fps"`
	HDR          HDRMode   `json:"hdr"`
	AllowUnknown bool      `json:"allow_unknown"`
}
type ImageSelection struct {
	ExcludedIndices []int     `json:"excluded_indices,omitempty"`
	Mode            ImageMode `json:"mode"`
	CandidateIDs    []string  `json:"candidate_ids"`
	Scenes          []string  `json:"scenes"`
	Formats         []string  `json:"formats"`
	FirstIndex      int       `json:"first_index"`
	LastIndex       int       `json:"last_index"`
}
type Selection struct {
	Video     VideoSelection  `json:"video"`
	Motion    *VideoSelection `json:"motion,omitempty"`
	Images    ImageSelection  `json:"images"`
	LivePhoto LiveMode        `json:"live_photo"`
}
type Naming struct {
	DirectoryTemplate string `json:"directory_template"`
	FileTemplate      string `json:"file_template"`
}

type ExistingPolicy int8

const (
	ExistingUnknown ExistingPolicy = 0
	Overwrite       ExistingPolicy = 1
	SkipExisting    ExistingPolicy = 2
)

type DedupMode int8

const (
	DedupOff   DedupMode = 0
	SameOutput DedupMode = 1
)

type IdentityConfidence int8

const (
	IdentityUnknown IdentityConfidence = 0
	IdentityWeak    IdentityConfidence = 1
	IdentityStrong  IdentityConfidence = 2
)

type SkipReason int8

const (
	SkipNone       SkipReason = 0
	SkipHistory    SkipReason = 1
	SkipFileExists SkipReason = 2
)

type ErrorKind int8

const (
	ErrorUnknown    ErrorKind = 0
	ErrorNetwork    ErrorKind = 1
	ErrorContent    ErrorKind = 2
	ErrorFileSystem ErrorKind = 3
	ErrorStorage    ErrorKind = 4
)

var (
	ErrNotFound  = errors.New("下载任务或文件不存在")
	ErrConflict  = errors.New("下载任务状态已变更")
	ErrBusy      = errors.New("下载目标正在使用")
	ErrClosing   = errors.New("下载服务正在关闭")
	ErrNoContent = errors.New("没有可下载内容，请修改媒体配置")
)

type Failure struct {
	Kind       ErrorKind `json:"kind"`
	Message    string    `json:"message"`
	HTTPStatus int       `json:"http_status"`
	Retryable  bool      `json:"retryable"`
}

func (f *Failure) Error() string { return f.Message }

type MediaConfig struct {
	Video           bool  `json:"video"`
	Images          bool  `json:"images"`
	VideoCover      bool  `json:"video_cover"`
	LivePhotoMotion bool  `json:"live_photo_motion"`
	LivePhotoStatic *bool `json:"live_photo_static,omitempty"`
	Pretty          bool  `json:"pretty"`
	Text            bool  `json:"text"`
	Raw             bool  `json:"raw"`
	Manifest        bool  `json:"manifest"`
}
type OutputConfig struct {
	Directory      string         `json:"directory"`
	ExistingPolicy ExistingPolicy `json:"existing_policy"`
}
type DedupConfig struct {
	Mode       DedupMode `json:"mode"`
	Force      bool      `json:"force"`
	StrictHash bool      `json:"strict_hash"`
}
type ExecutionConfig struct {
	ContinueOnError bool `json:"continue_on_error"`
	RetriesPerURL   int  `json:"retries_per_url"`
	MaxAttempts     int  `json:"max_attempts"`
}
type Config struct {
	SchemaVersion int             `json:"schema_version"`
	Media         MediaConfig     `json:"media"`
	Output        OutputConfig    `json:"output"`
	Dedup         DedupConfig     `json:"dedup"`
	Execution     ExecutionConfig `json:"execution"`
	Selection     Selection       `json:"selection"`
	Naming        Naming          `json:"naming"`
}

func Defaults(directory string) Config {
	return Config{SchemaVersion: 2, Media: MediaConfig{Video: true, Images: true, LivePhotoMotion: true, Pretty: true, Manifest: true},
		Output: OutputConfig{directory, Overwrite}, Dedup: DedupConfig{Mode: SameOutput}, Execution: ExecutionConfig{ContinueOnError: true, RetriesPerURL: 2, MaxAttempts: 12},
		Selection: Selection{Video: VideoSelection{Mode: VideoBest, AllowUnknown: true}, Images: ImageSelection{Mode: ImageBest}, LivePhoto: LiveBoth}}
}

type Representation struct {
	CodecGroup string   `json:"codec_group,omitempty"`
	Codec      string   `json:"codec,omitempty"`
	Format     string   `json:"format,omitempty"`
	Scene      string   `json:"scene,omitempty"`
	Width      *int64   `json:"width,omitempty"`
	Height     *int64   `json:"height,omitempty"`
	FPS        *float64 `json:"fps,omitempty"`
	ImageIndex *int     `json:"image_index,omitempty"`
	Bitrate    *int64   `json:"bitrate,omitempty"`
	StreamType *int64   `json:"stream_type,omitempty"`
	HDRType    *int64   `json:"hdr_type,omitempty"`
	Quality    string   `json:"quality,omitempty"`
	MediaID    string   `json:"media_id,omitempty"`
}
type Candidate struct {
	ID             string                `json:"id"`
	Kind           MediaKind             `json:"kind"`
	Representation Representation        `json:"representation"`
	URLs           []string              `json:"urls"`
	ExpectedBytes  *int64                `json:"expected_bytes"`
	LivePhoto      bool                  `json:"live_photo"`
	Scenes         []string              `json:"scenes"`
	Video          *content.VideoStream  `json:"video,omitempty"`
	Image          *content.ImageVariant `json:"image,omitempty"`
}
type CandidateCatalog struct {
	NoteType    string      `json:"note_type"`
	SnapshotID  string      `json:"snapshot_id"`
	Candidates  []Candidate `json:"candidates"`
	CodecGroups []string    `json:"codec_groups"`
	Scenes      []string    `json:"scenes"`
	Formats     []string    `json:"formats"`
}
type LivePair struct {
	ImageIndex int      `json:"image_index"`
	StaticKeys []string `json:"static_keys"`
	MotionKeys []string `json:"motion_keys"`
}
type PlannedItem struct {
	Sequence       int                `json:"sequence"`
	Kind           MediaKind          `json:"kind"`
	AssetKey       string             `json:"asset_key"`
	Confidence     IdentityConfidence `json:"confidence"`
	Representation Representation     `json:"representation"`
	RelativePath   string             `json:"relative_path"`
	URLs           []string           `json:"urls"`
	ExpectedBytes  *int64             `json:"expected_bytes"`
	Inline         []byte             `json:"-"`
	CandidateID    string             `json:"candidate_id,omitempty"`
}
type Plan struct {
	encodedBytes      int           // JSON size after assigning Hash, excluding inline bodies.
	NoteID            string        `json:"note_id"`
	SnapshotID        string        `json:"snapshot_id"`
	Title             string        `json:"title"`
	AuthorID          string        `json:"author_id"`
	AuthorName        string        `json:"author_name"`
	AccountID         string        `json:"account_id"`
	Config            Config        `json:"config"`
	RelativeDirectory string        `json:"relative_directory"`
	Items             []PlannedItem `json:"items"`
	Warnings          []string      `json:"warnings"`
	Hash              string        `json:"hash"`
	LivePairs         []LivePair    `json:"live_pairs"`
}
type CreateBatch struct {
	RequestID   string   `json:"request_id"`
	SnapshotIDs []string `json:"snapshot_ids"`
	Config      Config   `json:"config"`
}
type Batch struct {
	ID          string   `json:"id"`
	TaskIDs     []string `json:"task_ids"`
	CreatedAtMS int64    `json:"created_at_ms"`
}
type Preset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Config      Config `json:"config"`
	UpdatedAtMS int64  `json:"updated_at_ms"`
}
type SavePreset struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Config Config `json:"config"`
}
type PlanInput struct {
	SnapshotID string `json:"snapshot_id"`
	Config     Config `json:"config"`
}
type CreateTask struct {
	RequestID  string `json:"request_id"`
	SnapshotID string `json:"snapshot_id"`
	Config     Config `json:"config"`
}
type Task struct {
	Platform          site.Platform `json:"platform"`
	ID                string        `json:"id"`
	BatchID           string        `json:"batch_id"`
	LivePairs         []LivePair    `json:"live_pairs"`
	NoteID            string        `json:"note_id"`
	SnapshotID        string        `json:"snapshot_id"`
	Title             string        `json:"title"`
	AuthorID          string        `json:"author_id"`
	AuthorName        string        `json:"author_name"`
	AccountID         string        `json:"account_id"`
	State             State         `json:"state"`
	Config            Config        `json:"config"`
	RelativeDirectory string        `json:"relative_directory"`
	PlanHash          string        `json:"plan_hash"`
	PlannedItems      int           `json:"planned_items"`
	SuccessfulItems   int           `json:"successful_items"`
	SkippedItems      int           `json:"skipped_items"`
	FailedItems       int           `json:"failed_items"`
	FulfilledItems    int           `json:"fulfilled_items"`
	CompletedBytes    int64         `json:"completed_bytes"`
	TransferredBytes  int64         `json:"transferred_bytes"`
	CurrentItemID     string        `json:"current_item_id"`
	CurrentSequence   int           `json:"current_sequence"`
	CurrentBytes      int64         `json:"current_bytes"`
	CurrentTotal      *int64        `json:"current_total"`
	Failure           *Failure      `json:"failure"`
	CreatedAtMS       int64         `json:"created_at_ms"`
	StartedAtMS       *int64        `json:"started_at_ms"`
	FinishedAtMS      *int64        `json:"finished_at_ms"`
	UpdatedAtMS       int64         `json:"updated_at_ms"`
	Revision          int64         `json:"revision"`
	Preview           *TaskPreview  `json:"preview,omitempty"`
	HistoryAtMS       int64         `json:"history_at_ms"`
	QueuePosition     int           `json:"queue_position,omitempty"` // 1-based; -1 when the note is claimed.
}

// TaskProgress is a complete dynamic snapshot for one changed task. It can
// replace missed byte updates without carrying static configuration or media.
type TaskProgress struct {
	ID               string   `json:"id"`
	State            State    `json:"state"`
	PlannedItems     int      `json:"planned_items"`
	SuccessfulItems  int      `json:"successful_items"`
	SkippedItems     int      `json:"skipped_items"`
	FailedItems      int      `json:"failed_items"`
	FulfilledItems   int      `json:"fulfilled_items"`
	CompletedBytes   int64    `json:"completed_bytes"`
	TransferredBytes int64    `json:"transferred_bytes"`
	CurrentItemID    string   `json:"current_item_id"`
	CurrentSequence  int      `json:"current_sequence"`
	CurrentBytes     int64    `json:"current_bytes"`
	CurrentTotal     *int64   `json:"current_total"`
	Failure          *Failure `json:"failure"`
	StartedAtMS      *int64   `json:"started_at_ms"`
	FinishedAtMS     *int64   `json:"finished_at_ms"`
	UpdatedAtMS      int64    `json:"updated_at_ms"`
	Revision         int64    `json:"revision"`
}

func (t *Task) progress() TaskProgress {
	return TaskProgress{
		ID: t.ID, State: t.State, PlannedItems: t.PlannedItems, SuccessfulItems: t.SuccessfulItems,
		SkippedItems: t.SkippedItems, FailedItems: t.FailedItems, FulfilledItems: t.FulfilledItems,
		CompletedBytes: t.CompletedBytes, TransferredBytes: t.TransferredBytes, CurrentItemID: t.CurrentItemID,
		CurrentSequence: t.CurrentSequence, CurrentBytes: t.CurrentBytes, CurrentTotal: t.CurrentTotal,
		Failure: t.Failure, StartedAtMS: t.StartedAtMS, FinishedAtMS: t.FinishedAtMS,
		UpdatedAtMS: t.UpdatedAtMS, Revision: t.Revision,
	}
}

type TaskSummary struct {
	TaskProgress
	Platform      site.Platform `json:"platform"`
	NoteID        string        `json:"note_id"`
	SnapshotID    string        `json:"snapshot_id"`
	Title         string        `json:"title"`
	AuthorID      string        `json:"author_id"`
	AuthorName    string        `json:"author_name"`
	AccountID     string        `json:"account_id"`
	CreatedAtMS   int64         `json:"created_at_ms"`
	Preview       *TaskPreview  `json:"preview,omitempty"`
	QueuePosition int           `json:"queue_position,omitempty"`
}

type SummaryPage struct {
	Items   []TaskSummary `json:"items"`
	HasMore bool          `json:"has_more"`
	Total   int64         `json:"total"`
	Facets  ListFacets    `json:"facets"`
}

type SavedPreviewFile struct {
	ID   string    `json:"id"`
	Kind MediaKind `json:"kind"`
}
type TaskPreview struct {
	CoverURL     string             `json:"cover_url"`
	Images       int                `json:"images"`
	Videos       int                `json:"videos"`
	Motions      int                `json:"motions"`
	Texts        int                `json:"texts"`
	Extras       int                `json:"extras"`
	Reused       int                `json:"reused"`
	Files        []SavedPreviewFile `json:"files"`
	ActiveMillis *int64             `json:"active_millis"`
}
type Item struct {
	ID     string `json:"id"`
	TaskID string `json:"task_id"`
	PlannedItem
	State            ItemState `json:"state"`
	TransferredBytes int64     `json:"transferred_bytes"`
	CurrentBytes     int64     `json:"current_bytes"`
	CurrentTotal     *int64    `json:"current_total"`
	Result           Result    `json:"result"`
	Failure          *Failure  `json:"failure"`
	Attempts         int       `json:"attempts"`
}
type Result struct {
	Root         string     `json:"root"`
	RelativePath string     `json:"relative_path"`
	Bytes        int64      `json:"bytes"`
	SHA256       string     `json:"sha256"`
	MtimeMS      int64      `json:"mtime_ms"`
	SkipReason   SkipReason `json:"skip_reason"`
	ReusedItemID string     `json:"reused_item_id"`
}
type Prepared struct {
	TemporaryPath string
	Bytes         int64
	SHA256        string
}
type FinalizeEntry struct {
	Item     Item
	Task     Task
	Prepared Prepared
}
type CoveredFile struct {
	ID     string
	Result Result
}
type Progress struct {
	CurrentBytes int64
	Delta        int64
	Total        *int64
}
type Attempt struct {
	ItemID        string
	Number        int
	EndpointIndex int
	Status        int
	StartedAtMS   int64
	FinishedAtMS  int64
	Error         string
}
type ListInput struct {
	Sort       string    `json:"sort,omitempty"`
	Limit      int       `json:"limit"`
	Page       int       `json:"page,omitempty"`
	BeforeAtMS int64     `json:"before_at_ms"`
	BeforeID   string    `json:"before_id"`
	State      State     `json:"state"`
	NoteID     string    `json:"note_id"`
	AuthorID   string    `json:"author_id"`
	Search     string    `json:"search,omitempty"`
	SinceMS    int64     `json:"since_ms,omitempty"`
	BatchID    string    `json:"batch_id,omitempty"`
	Group      ListGroup `json:"group"`
	UntilMS    int64     `json:"until_ms"`
}
type Page struct {
	Items    []Task     `json:"items"`
	HasMore  bool       `json:"has_more"`
	NextAtMS int64      `json:"next_at_ms"`
	NextID   string     `json:"next_id"`
	Total    int64      `json:"total"`
	Facets   ListFacets `json:"facets"`
}
type ListFacets struct {
	Transferring int64 `json:"transferring"`
	Waiting      int64 `json:"waiting"`
	Ended        int64 `json:"ended"`
	All          int64 `json:"all"`
	Pending      int64 `json:"pending"`
	Active       int64 `json:"active"`
	Paused       int64 `json:"paused"`
	Attention    int64 `json:"attention"`
	Ongoing      int64 `json:"ongoing"`
	Finished     int64 `json:"finished"`
}

// Executor owns HTTP and filesystem handles; the service owns DB transitions.
type Executor interface {
	Prepare(context.Context, Config, Item, func(Progress), func(Attempt)) (Prepared, error)
	Commit(context.Context, Config, Item, Prepared) (Result, error)
	Discard(Config, Prepared) error
	Verify(context.Context, Result, bool) bool
	Existing(context.Context, Config, Item) (Result, bool, error)
	Close() error
}
