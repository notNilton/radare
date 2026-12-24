package workers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"radare-datarecon/apps/backend/internal/hub"
	"radare-datarecon/apps/backend/internal/models"
	"radare-datarecon/apps/backend/internal/reconciliation"
	"radare-datarecon/apps/backend/internal/repositories"
	"radare-datarecon/database"
	"time"

	"gonum.org/v1/gonum/mat"
	"gorm.io/gorm"
)

// ClosingType identifies the scheduled closing cadence.
type ClosingType string

const (
	ClosingTypeShift   ClosingType = "shift"
	ClosingTypeDaily   ClosingType = "daily"
	ClosingTypeMonthly ClosingType = "monthly"
)

// IsValidClosingType reports whether ct is a supported closing type.
func IsValidClosingType(ct ClosingType) bool {
	return ct == ClosingTypeShift || ct == ClosingTypeDaily || ct == ClosingTypeMonthly
}

// ErrClosingAlreadyLocked is returned when attempting to approve or mutate a locked closing snapshot.
var ErrClosingAlreadyLocked = errors.New("closing snapshot is already locked")

// ClosingSnapshot stores an immutable reconciliation snapshot for a scheduled closing window.
type ClosingSnapshot struct {
	ID                  uint                     `gorm:"primarykey" json:"id"`
	CreatedAt           time.Time                `json:"created_at"`
	UpdatedAt           time.Time                `json:"updated_at"`
	TenantID            uint                     `gorm:"not null;index" json:"tenant_id"`
	WorkspaceID         uint                     `gorm:"not null;index" json:"workspace_id"`
	WorkspaceVersionID  *uint                    `json:"workspace_version_id,omitempty"`
	WorkspaceVersionNum int                      `gorm:"not null;default:0" json:"workspace_version_num"`
	ClosingType         ClosingType              `gorm:"not null" json:"closing_type"`
	WindowStart         time.Time                `gorm:"not null" json:"window_start"`
	WindowEnd           time.Time                `gorm:"not null" json:"window_end"`
	RawInput            map[string]interface{}   `gorm:"serializer:json;type:jsonb;not null" json:"raw_input"`
	ReconciledResult    map[string]interface{}   `gorm:"serializer:json;type:jsonb;not null" json:"reconciled_result"`
	GlobalTestSummary   map[string]interface{}   `gorm:"serializer:json;type:jsonb;not null" json:"global_test_summary"`
	NodalTestSummary    []map[string]interface{} `gorm:"serializer:json;type:jsonb;not null" json:"nodal_test_summary"`
	ApprovedBy          *uint                    `json:"approved_by,omitempty"`
	ApprovedAt          *time.Time               `json:"approved_at,omitempty"`
	ApprovalComment     string                   `gorm:"not null;default:''" json:"approval_comment"`
	Locked              bool                     `gorm:"not null;default:false" json:"locked"`
}

// TableName returns the database table name for ClosingSnapshot.
func (ClosingSnapshot) TableName() string {
	return "closing_snapshots"
}

// ClosingSnapshotFilter defines query filters for listing closing snapshots.
type ClosingSnapshotFilter struct {
	WorkspaceID *uint
	ClosingType string
	Locked      *bool
	From        *time.Time
	To          *time.Time
	Page        int
	PageSize    int
}

// ReconciliationTask represents a reconciliation job to be processed in the background.
type ReconciliationTask struct {
	Measurements []float64
	Tolerances   []float64
	Constraints  [][]float64
	TagNames     []string
	UserID       uint
	TenantID     *uint
	WorkspaceID  *uint
	ClosingType  *ClosingType
	WindowStart  *time.Time
	WindowEnd    *time.Time
}

var (
	// ReconciliationQueue is the channel where reconciliation tasks are sent.
	ReconciliationQueue = make(chan ReconciliationTask, 100)
)

// EnqueueReconciliation adds a task to the reconciliation queue.
func EnqueueReconciliation(task ReconciliationTask) {
	select {
	case ReconciliationQueue <- task:
		slog.Debug("Reconciliation task enqueued", "user_id", task.UserID)
	default:
		slog.Warn("Reconciliation queue full, dropping task", "user_id", task.UserID)
	}
}

// StartReconciliationWorker starts a pool of goroutines to process reconciliation tasks.
func StartReconciliationWorker(ctx context.Context, numWorkers int) {
	for i := 0; i < numWorkers; i++ {
		go func(workerID int) {
			slog.Info("Reconciliation worker started", "worker_id", workerID)
			for {
				select {
				case <-ctx.Done():
					slog.Info("Reconciliation worker stopping", "worker_id", workerID)
					return
				case task := <-ReconciliationQueue:
					processTask(ctx, task)
				}
			}
		}(i)
	}
}

func processTask(ctx context.Context, task ReconciliationTask) {
	// Reconstruct constraints matrix
	rows := len(task.Constraints)
	if rows == 0 {
		return
	}
	cols := len(task.Constraints[0])
	constraints := mat.NewDense(rows, cols, nil)
	for i, row := range task.Constraints {
		constraints.SetRow(i, row)
	}

	// Perform reconciliation
	result, err := reconciliation.Reconcile(task.Measurements, task.Tolerances, constraints)
	if err != nil {
		slog.Error("Background reconciliation failed", "error", err, "user_id", task.UserID)
		hub.Default.Broadcast(hub.TypeReconciliationError, map[string]interface{}{
			"error":   fmt.Sprintf("Background reconciliation failed: %v", err),
			"user_id": task.UserID,
		})
		return
	}

	// Calculate corrections
	corrections := make([]float64, len(task.Measurements))
	for i := range task.Measurements {
		corrections[i] = result.ReconciledValues[i] - task.Measurements[i]
	}

	// Determine status
	status := "Inconsistente"
	if result.GlobalTest.StatisticalValidity {
		status = "Consistente"
	}

	outlierTag := ""
	if result.GlobalTest.OutlierIndex >= 0 && result.GlobalTest.OutlierIndex < len(task.TagNames) {
		outlierTag = task.TagNames[result.GlobalTest.OutlierIndex]
	}

	// Resolve the latest workspace version when the caller provides a workspace_id.
	var workspaceVersionID *uint
	var workspaceVersionNum int
	if task.WorkspaceID != nil && *task.WorkspaceID > 0 {
		vRepo := repositories.NewWorkspaceVersionRepository(database.CoreDB)
		if task.TenantID != nil {
			if latest, err := vRepo.LatestByWorkspaceAndTenant(*task.WorkspaceID, *task.TenantID); err == nil {
				workspaceVersionID = &latest.ID
				workspaceVersionNum = latest.VersionNum
			}
		}
	}

	// Save to DB
	repository := repositories.NewReconciliationRepository(database.CoreDB)
	dbRecon := models.Reconciliation{
		UserID:              task.UserID,
		TenantID:            task.TenantID,
		WorkspaceVersionID:  workspaceVersionID,
		Measurements:        task.Measurements,
		Tolerances:          task.Tolerances,
		Constraints:         task.Constraints,
		ReconciledValues:    result.ReconciledValues,
		Corrections:         corrections,
		ConsistencyStatus:   status,
		ChiSquare:           result.GlobalTest.Statistic,
		CriticalValue:       result.GlobalTest.CriticalValue,
		StatisticalValidity: result.GlobalTest.StatisticalValidity,
		ConfidenceScore:     result.GlobalTest.ConfidenceScore,
		OutlierIndex:        result.GlobalTest.OutlierIndex,
		OutlierTag:          outlierTag,
		OutlierContribution: result.GlobalTest.OutlierContribution,
	}

	if err := repository.Create(&dbRecon); err != nil {
		slog.Error("Failed to save background reconciliation", "error", err, "user_id", task.UserID)
	}

	// Persist immutable closing snapshot when this task belongs to a scheduled closing.
	if task.ClosingType != nil && IsValidClosingType(*task.ClosingType) && task.WorkspaceID != nil && task.TenantID != nil {
		windowStart, windowEnd := ComputeClosingWindow(*task.ClosingType, time.Now().UTC())
		if task.WindowStart != nil {
			windowStart = task.WindowStart.UTC()
		}
		if task.WindowEnd != nil {
			windowEnd = task.WindowEnd.UTC()
		}

		snapshot := ClosingSnapshot{
			TenantID:            *task.TenantID,
			WorkspaceID:         *task.WorkspaceID,
			WorkspaceVersionID:  workspaceVersionID,
			WorkspaceVersionNum: workspaceVersionNum,
			ClosingType:         *task.ClosingType,
			WindowStart:         windowStart,
			WindowEnd:           windowEnd,
			RawInput: map[string]interface{}{
				"measurements": task.Measurements,
				"tolerances":   task.Tolerances,
				"constraints":  task.Constraints,
				"tag_names":    task.TagNames,
			},
			ReconciledResult: map[string]interface{}{
				"reconciled_values":  result.ReconciledValues,
				"corrections":        corrections,
				"consistency_status": status,
			},
			GlobalTestSummary: map[string]interface{}{
				"chi_square":           result.GlobalTest.Statistic,
				"critical_value":       result.GlobalTest.CriticalValue,
				"statistical_validity": result.GlobalTest.StatisticalValidity,
				"confidence_score":     result.GlobalTest.ConfidenceScore,
				"degrees_of_freedom":   result.DegreesOfFreedom,
				"outlier_index":        result.GlobalTest.OutlierIndex,
				"outlier_tag":          outlierTag,
				"outlier_contribution": result.GlobalTest.OutlierContribution,
			},
			NodalTestSummary: BuildNodalTestSummary(task.Measurements, result.ReconciledValues, task.Constraints),
		}

		if err := CreateClosingSnapshot(database.CoreDB, &snapshot); err != nil {
			slog.Error("Failed to save closing snapshot",
				"error", err,
				"workspace_id", *task.WorkspaceID,
				"closing_type", *task.ClosingType,
			)
		}
	}

	// Log snapshot
	database.LogReconciliationSnapshot(database.LogDB, &task.UserID, task.WorkspaceID, status, result.GlobalTest.Statistic, result.GlobalTest.ConfidenceScore, map[string]interface{}{
		"measurements":      task.Measurements,
		"tolerances":        task.Tolerances,
		"constraints":       task.Constraints,
		"reconciled_values": result.ReconciledValues,
		"corrections":       corrections,
		"outlier_index":     result.GlobalTest.OutlierIndex,
		"outlier_tag":       outlierTag,
		"background":        true,
	})

	// Broadcast result
	hub.Default.Broadcast(hub.TypeReconciliationResult, map[string]interface{}{
		"status":               status,
		"chi_square":           result.GlobalTest.Statistic,
		"critical_value":       result.GlobalTest.CriticalValue,
		"statistical_validity": result.GlobalTest.StatisticalValidity,
		"confidence_score":     result.GlobalTest.ConfidenceScore,
		"outlier_index":        result.GlobalTest.OutlierIndex,
		"outlier_tag":          outlierTag,
		"outlier_contribution": result.GlobalTest.OutlierContribution,
		"user_id":              task.UserID,
		"background":           true,
	})

	slog.Info("Background reconciliation completed", "user_id", task.UserID, "status", status)
}

// BuildNodalTestSummary computes per-constraint residual balances before and after reconciliation.
func BuildNodalTestSummary(measurements, reconciled []float64, constraints [][]float64) []map[string]interface{} {
	summary := make([]map[string]interface{}, 0, len(constraints))
	for rowIdx, row := range constraints {
		var rawResidual, reconciledResidual float64
		for colIdx, coeff := range row {
			if colIdx < len(measurements) {
				rawResidual += coeff * measurements[colIdx]
			}
			if colIdx < len(reconciled) {
				reconciledResidual += coeff * reconciled[colIdx]
			}
		}
		summary = append(summary, map[string]interface{}{
			"node_index":          rowIdx,
			"raw_residual":        rawResidual,
			"reconciled_residual": reconciledResidual,
			"balanced":            math.Abs(reconciledResidual) < 1e-6,
		})
	}
	return summary
}

// CreateClosingSnapshot persists a new closing snapshot record.
func CreateClosingSnapshot(db *gorm.DB, snapshot *ClosingSnapshot) error {
	if db == nil {
		return errors.New("database connection is nil")
	}
	return db.Create(snapshot).Error
}

// ListClosingSnapshots returns paginated closing snapshots for a tenant.
func ListClosingSnapshots(db *gorm.DB, tenantID uint, filter ClosingSnapshotFilter) ([]ClosingSnapshot, int64, error) {
	if db == nil {
		return nil, 0, errors.New("database connection is nil")
	}

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}

	query := db.Model(&ClosingSnapshot{}).Where("tenant_id = ?", tenantID)
	if filter.WorkspaceID != nil {
		query = query.Where("workspace_id = ?", *filter.WorkspaceID)
	}
	if filter.ClosingType != "" {
		query = query.Where("closing_type = ?", filter.ClosingType)
	}
	if filter.Locked != nil {
		query = query.Where("locked = ?", *filter.Locked)
	}
	if filter.From != nil {
		query = query.Where("window_end >= ?", *filter.From)
	}
	if filter.To != nil {
		query = query.Where("window_start <= ?", *filter.To)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var snapshots []ClosingSnapshot
	if err := query.Order("window_end DESC, id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&snapshots).Error; err != nil {
		return nil, 0, err
	}

	return snapshots, total, nil
}

// GetClosingSnapshot fetches a single closing snapshot scoped to a tenant.
func GetClosingSnapshot(db *gorm.DB, id uint, tenantID uint) (*ClosingSnapshot, error) {
	if db == nil {
		return nil, errors.New("database connection is nil")
	}

	var snapshot ClosingSnapshot
	if err := db.Where("id = ? AND tenant_id = ?", id, tenantID).First(&snapshot).Error; err != nil {
		return nil, err
	}
	return &snapshot, nil
}

// ApproveClosingSnapshot records approval metadata and locks the snapshot against further mutation.
func ApproveClosingSnapshot(db *gorm.DB, id uint, tenantID uint, userID uint, comment string, approvedAt time.Time) (*ClosingSnapshot, error) {
	if db == nil {
		return nil, errors.New("database connection is nil")
	}

	var snapshot ClosingSnapshot
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND tenant_id = ?", id, tenantID).First(&snapshot).Error; err != nil {
			return err
		}
		if snapshot.Locked {
			return ErrClosingAlreadyLocked
		}

		ts := approvedAt.UTC()
		snapshot.ApprovedBy = &userID
		snapshot.ApprovedAt = &ts
		snapshot.ApprovalComment = comment
		snapshot.Locked = true

		return tx.Model(&ClosingSnapshot{}).
			Where("id = ? AND tenant_id = ? AND locked = ?", id, tenantID, false).
			Updates(map[string]interface{}{
				"approved_by":      userID,
				"approved_at":      ts,
				"approval_comment": comment,
				"locked":           true,
			}).Error
	})
	if err != nil {
		return nil, err
	}

	return &snapshot, nil
}
