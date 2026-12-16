package controllers

import (
	"CompeManage_backend/database"
	"CompeManage_backend/middleware"
	"CompeManage_backend/models"
	"CompeManage_backend/utils"
	"context"
	"crypto/md5"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const maxBusinessAttachments = 5
const maxWorkAttachments = 10

func attachmentURLCount(value string) int {
	return len(attachmentURLs(value))
}

func attachmentURLsToLegacyString(value string) string {
	return strings.Join(attachmentURLs(value), ",")
}

func attachmentURLs(value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if strings.HasPrefix(value, "[") {
		var refs []struct {
			URL string `json:"url"`
		}
		if json.Unmarshal([]byte(value), &refs) == nil {
			urls := make([]string, 0, len(refs))
			for _, ref := range refs {
				if url := strings.TrimSpace(ref.URL); url != "" {
					urls = append(urls, url)
				}
			}
			return urls
		}
	}
	urls := make([]string, 0)
	for _, url := range strings.Split(value, ",") {
		if url = strings.TrimSpace(url); url != "" {
			urls = append(urls, url)
		}
	}
	return urls
}

var uploadDirs = map[string]string{
	"feedback":           "static/feedback",
	"notice":             "static/notices",
	"notice_attachment":  "static/notices", // Legacy alias used by older notice upload forms.
	"reg_attachment":     "static/reg_attachments",
	"competition_work":   "static/reg_attachments",
	"award_proof":        "static/award_proofs",
	"award_cert":         "static/temp", // Legacy student uploads retained this business type.
	"declare_attachment": "static/declare_attachments",
	"summary_attachment": "static/summary_attachments",
	"temp":               "static/temp", // Legacy temporary uploads; new forms should use a business type.
}

var knownMimeTypes = map[string]string{
	".webp": "image/webp",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".pdf":  "application/pdf",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".csv":  "text/csv; charset=utf-8",
	".zip":  "application/zip",
	".rar":  "application/vnd.rar",
	".ppt":  "application/vnd.ms-powerpoint",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
}

func mimeTypeForExtension(ext string) string {
	if contentType, ok := knownMimeTypes[strings.ToLower(ext)]; ok {
		return contentType
	}
	if contentType := mime.TypeByExtension(ext); contentType != "" {
		return contentType
	}
	return "application/octet-stream"
}

//go:embed upload_policy.json
var uploadPolicyJSON []byte

type attachmentUploadPolicy struct {
	MaxSizeMb       int64               `json:"maxSizeMb"`
	ExtensionGroups map[string][]string `json:"extensionGroups"`
	BusinessTypes   map[string]string   `json:"businessTypes"`
}

var uploadPolicy = func() attachmentUploadPolicy {
	var policy attachmentUploadPolicy
	if err := json.Unmarshal(uploadPolicyJSON, &policy); err != nil {
		panic(fmt.Errorf("读取附件上传规则: %w", err))
	}
	for bizType := range uploadDirs {
		if len(policy.ExtensionGroups[policy.BusinessTypes[bizType]]) == 0 {
			panic(fmt.Sprintf("缺少附件格式规则: %s", bizType))
		}
	}
	if policy.MaxSizeMb <= 0 {
		panic("附件大小上限必须大于零")
	}
	return policy
}()

func calcUploadFileHash(file *multipart.FileHeader, bizType string, uploaderID uint) (string, error) {
	src, err := file.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()
	digest := md5.New()
	if bizType == "award_cert" || bizType == "award_proof" || bizType == "feedback" {
		// Keep private uploads scoped to their uploader.
		digest = sha256.New()
		fmt.Fprintf(digest, "%d:", uploaderID)
	}
	if _, err := io.Copy(digest, src); err != nil {
		return "", err
	}
	// Keep the existing 32-character file identifier used by download and cleanup links.
	return hex.EncodeToString(digest.Sum(nil)[:md5.Size]), nil
}

// sanitizeFilename 清理文件名，去除危险字符
func sanitizeFilename(filename string) string {
	filename = filepath.Base(filename)
	filename = strings.ReplaceAll(filename, " ", "_")
	filename = strings.ReplaceAll(filename, ",", "_")
	filename = strings.ReplaceAll(filename, "..", "")
	return filename
}

func UploadFile(c *gin.Context) {
	bizType := strings.TrimSpace(c.PostForm("type"))
	savePathRoot, ok := uploadDirs[bizType]
	if !ok {
		utils.BadRequest(c, "上传业务类型无效")
		return
	}

	file, err := c.FormFile("file")
	if err != nil {
		utils.BadRequest(c, "未检测到文件")
		return
	}

	if file.Size > uploadPolicy.MaxSizeMb<<20 {
		utils.BadRequest(c, fmt.Sprintf("文件大小不能超过%dMB", uploadPolicy.MaxSizeMb))
		return
	}

	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !slices.Contains(uploadPolicy.ExtensionGroups[uploadPolicy.BusinessTypes[bizType]], ext) {
		utils.BadRequest(c, "该类附件不支持此文件格式")
		return
	}

	uploaderID, _ := c.Get("user_id")
	uid, _ := uploaderID.(uint)
	if bizType == "feedback" && slices.Contains(uploadPolicy.ExtensionGroups["images"], ext) && !validFeedbackImage(file, ext) {
		utils.BadRequest(c, "图片内容与格式不符，请重新选择 JPG、PNG 或 WebP 图片")
		return
	}
	fileHash, err := calcUploadFileHash(file, bizType, uid)
	if err != nil {
		utils.InternalServerError(c, "文件校验失败", err)
		return
	}

	originalName := sanitizeFilename(file.Filename)
	dir := filepath.Join(savePathRoot, time.Now().Format("200601"))
	dst := filepath.Join(dir, fileHash+"_"+originalName)
	record := models.FileRecord{
		FileHash:     fileHash,
		OriginalName: originalName,
		StoragePath:  "/" + filepath.ToSlash(dst),
		FileSize:     file.Size,
		FileExt:      ext,
		BizType:      bizType,
		UploaderID:   uid,
	}

	// The unique index serializes duplicate uploads. Publish the row after the file is ready.
	db := database.DB.WithContext(c.Request.Context())
	var storageErr error
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		storageErr = saveUploadToDisk(file, dst)
		return storageErr
	})
	if storageErr != nil {
		utils.InternalServerError(c, "文件保存失败", storageErr)
		return
	}
	if err != nil {
		var duplicate *mysql.MySQLError
		if !errors.As(err, &duplicate) || duplicate.Number != 1062 {
			utils.InternalServerError(c, "文件记录保存失败", err)
			return
		}
		var existingRecord models.FileRecord
		if lookupErr := db.Where("file_hash = ? AND biz_type = ?", fileHash, bizType).First(&existingRecord).Error; lookupErr != nil || existingRecord.StoragePath == "" {
			utils.InternalServerError(c, "文件记录保存失败", err)
			return
		}
		record = existingRecord
	}

	utils.Success(c, gin.H{
		"url":       buildDownloadURL(record.BizType, record.FileHash, record.OriginalName),
		"name":      record.OriginalName,
		"size":      record.FileSize,
		"file_ext":  record.FileExt,
		"mime_type": mimeTypeForExtension(record.FileExt),
	})
}

func saveUploadToDisk(file *multipart.FileHeader, dst string) error {
	src, err := file.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, copyErr := io.Copy(temp, src)
	closeErr := temp.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return err
	}
	return os.Rename(temp.Name(), dst)
}

// buildDownloadURL 构造受控下载 URL
func buildDownloadURL(bizType, fileHash, originalName string) string {
	return fmt.Sprintf("/api/file/download/%s/%s_%s", bizType, fileHash, url.PathEscape(originalName))
}

// DownloadFile 处理文件下载/预览，支持权限校验
// URL: GET /api/file/download/:type/:filename
func DownloadFile(c *gin.Context) {
	fileType := c.Param("type")
	filename := c.Param("filename")

	if _, ok := uploadDirs[fileType]; !ok {
		utils.BadRequest(c, "不支持的文件类型")
		return
	}

	// 从 filename 提取附件标识（格式: hash_originalname）
	fileHash := strings.SplitN(filename, "_", 2)[0]
	if len(fileHash) != 32 {
		utils.BadRequest(c, "无效的文件名格式")
		return
	}

	ctx := c.Request.Context()
	db := database.DB.WithContext(ctx)

	// 查询 file_records 验证文件存在且属于该 biz_type
	var record models.FileRecord
	if err := db.Where("file_hash = ? AND biz_type = ?", fileHash, fileType).First(&record).Error; err != nil {
		utils.NotFound(c, "文件不存在")
		return
	}

	// 鉴权：上传者本人 / 管理员 / 赛事负责人 / 同团队成员
	if !canAccessFile(ctx, c, fileType, record) {
		utils.Forbidden(c, "无权限访问此文件")
		return
	}

	// 拼接物理文件路径
	relativePath := strings.TrimPrefix(record.StoragePath, "/")
	filePath := filepath.FromSlash(relativePath)

	if _, err := os.Stat(filePath); err != nil {
		utils.NotFound(c, "文件已丢失，请重新上传")
		return
	}

	// 设置原始文件名，前端按返回的 MIME 类型决定预览或下载。
	// 中文 filename 用 URL 编码防止乱码。
	encodedName := url.QueryEscape(record.OriginalName)
	disposition := fmt.Sprintf("attachment; filename*=UTF-8''%s", encodedName)
	c.Header("Content-Disposition", disposition)
	contentType := mimeTypeForExtension(record.FileExt)
	c.Header("Content-Type", contentType)
	c.Header("X-Content-Type-Options", "nosniff")

	data, err := os.ReadFile(filePath)
	if err != nil {
		utils.NotFound(c, "文件读取失败")
		return
	}
	c.Data(200, contentType, data)
}

// DeleteUnlinkedUpload removes an uploaded file after a form discards it, but only while no business record references it.
func DeleteUnlinkedUpload(c *gin.Context) {
	fileType := c.Param("type")
	filename := c.Param("filename")
	if _, ok := uploadDirs[fileType]; !ok {
		utils.BadRequest(c, "不支持的文件类型")
		return
	}
	parts := strings.SplitN(filename, "_", 2)
	if len(parts) != 2 || len(parts[0]) != 32 {
		utils.BadRequest(c, "无效的文件名格式")
		return
	}

	uidValue, exists := c.Get("user_id")
	uid, valid := uidValue.(uint)
	if !exists || !valid {
		utils.Success(c, gin.H{"removed": false})
		return
	}

	removed, err := deleteUnlinkedFile(c.Request.Context(), uid, parts[0], fileType)
	if err != nil {
		utils.InternalServerError(c, "清理未使用附件失败", err)
		return
	}
	utils.Success(c, gin.H{"removed": removed})
}

func deleteUnlinkedFile(ctx context.Context, uid uint, hash, fileType string) (bool, error) {
	removed := false
	err := database.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var record models.FileRecord
		// Award submission locks the same file row before storing a reference.
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("file_hash = ? AND biz_type = ?", hash, fileType).First(&record).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if record.UploaderID != uid || fileRecordIsReferenced(tx, record) {
			return nil
		}
		if err := tx.Delete(&record).Error; err != nil {
			return err
		}
		if record.StoragePath != "" {
			filePath := filepath.FromSlash(strings.TrimPrefix(record.StoragePath, "/"))
			if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		removed = true
		return nil
	})
	return removed, err
}

func fileRecordIsReferenced(tx *gorm.DB, record models.FileRecord) bool {
	pattern := "%" + record.FileHash + "%"
	url := buildDownloadURL(record.BizType, record.FileHash, record.OriginalName)
	if record.BizType == "feedback" {
		var count int64
		err := tx.Model(&models.Feedback{}).Where("JSON_CONTAINS(images, JSON_QUOTE(?))", url).Count(&count).Error
		return err != nil || count > 0
	}
	checks := []struct {
		model interface{}
		query string
		args  []interface{}
	}{
		{&models.Notice{}, "attachment LIKE ?", []interface{}{pattern}},
		{&models.CompDeclaration{}, "attachment_path LIKE ?", []interface{}{pattern}},
		{&models.Summary{}, "attachments LIKE ?", []interface{}{pattern}},
		{&models.Register{}, "attachment_url LIKE ? OR work_attachment_url LIKE ?", []interface{}{pattern, pattern}},
		{&models.Award{}, "proof_url LIKE ? OR JSON_CONTAINS(proof_urls, JSON_QUOTE(?)) OR JSON_CONTAINS(proof_urls, JSON_QUOTE(?))", []interface{}{pattern, url, record.StoragePath}},
	}
	for _, check := range checks {
		var count int64
		if err := tx.Model(check.model).Where(check.query, check.args...).Count(&count).Error; err != nil {
			return true
		}
		if count > 0 {
			return true
		}
	}
	return false
}

// canAccessFile 判断当前用户是否有权限访问指定文件
func canAccessFile(ctx context.Context, c *gin.Context, fileType string, record models.FileRecord) bool {
	userID, exists := c.Get("user_id")
	if !exists {
		return false
	}
	uid := userID.(uint)

	// 上传者本人
	if record.UploaderID == uid {
		return true
	}

	if fileType == "feedback" {
		return models.AccessRole(c.GetString("role_code")) == "school_admin"
	}
	// 校管理员可访问全部受控文件；院管理员仅可访问管理学院赛事文件。
	scope, err := GetUserAccessScope(ctx, uid)
	if err == nil {
		if scope.IsSchoolAdmin() {
			return true
		}
		if scope.IsCollegeAdmin() && scope.ManagedCollegeID != nil {
			compID := findCompIDByStoragePath(ctx, record.StoragePath)
			if compID != 0 {
				if allowed, err := competitionScopeContains(database.DB.WithContext(ctx), scope, compID); err == nil && allowed {
					return true
				}
			}
		}
	}

	switch fileType {
	case "notice", "notice_attachment":
		return true
	case "declare_attachment":
		return canAccessDeclarationFile(ctx, scope, record)
	case "summary_attachment":
		return canAccessSummaryFile(ctx, scope, record)
	case "reg_attachment":
		if isTeamMemberForFile(ctx, uid, record.StoragePath) {
			return true
		}
		return !scope.IsCollegeAdmin() && isCompManagerForFile(ctx, uid, record.StoragePath)
	case "competition_work":
		if isTeamMemberForFile(ctx, uid, record.StoragePath) {
			return true
		}
		if !scope.IsCollegeAdmin() && isCompManagerForFile(ctx, uid, record.StoragePath) {
			return true
		}
		return isExpertForFile(ctx, uid, record.StoragePath)
	case "award_proof", "award_cert":
		return canAccessAwardProof(ctx, c, uid, scope, record)
	case "temp":
		// Legacy temp files may still be linked to summaries or declarations.
		return canAccessAwardProof(ctx, c, uid, scope, record) ||
			canAccessDeclarationFile(ctx, scope, record) ||
			canAccessSummaryFile(ctx, scope, record)
	}

	return false
}

func canAccessDeclarationFile(ctx context.Context, scope *UserAccessScope, record models.FileRecord) bool {
	if scope == nil || record.FileHash == "" {
		return false
	}

	var declarations []models.CompDeclaration
	if err := database.DB.WithContext(ctx).
		Where("attachment_path LIKE ?", "%"+record.FileHash+"%").
		Find(&declarations).Error; err != nil {
		return false
	}
	for _, declaration := range declarations {
		if strings.Contains(declaration.AttachmentPath, record.FileHash) && canAccessDeclaration(scope, declaration) {
			return true
		}
	}
	return false
}

func canAccessSummaryFile(ctx context.Context, scope *UserAccessScope, record models.FileRecord) bool {
	if scope == nil || record.FileHash == "" {
		return false
	}

	var summaries []models.Summary
	if err := database.DB.WithContext(ctx).
		Select("comp_id", "attachments").
		Where("attachments LIKE ?", "%"+record.FileHash+"%").
		Find(&summaries).Error; err != nil {
		return false
	}
	for _, summary := range summaries {
		if !strings.Contains(summary.Attachments, record.FileHash) {
			continue
		}
		var comp models.CompDirectory
		if err := database.DB.WithContext(ctx).
			Select("id", "manager_id", "manager_ids", "college_id").
			First(&comp, summary.CompID).Error; err == nil && canAccessLoadedCompetition(database.DB.WithContext(ctx), scope, comp) {
			return true
		}
	}
	return false
}

func canAccessAwardProof(ctx context.Context, c *gin.Context, uid uint, scope *UserAccessScope, record models.FileRecord) bool {
	url := buildDownloadURL(record.BizType, record.FileHash, record.OriginalName)
	db := database.DB.WithContext(ctx)
	q := db.Model(&models.Award{}).
		Joins("JOIN comp_directories cd ON cd.id = awards.comp_id AND cd.delete_time IS NULL").
		Where("(awards.proof_url IN ? OR JSON_CONTAINS(awards.proof_urls, JSON_QUOTE(?)) OR JSON_CONTAINS(awards.proof_urls, JSON_QUOTE(?)))", []string{url, record.StoragePath}, url, record.StoragePath)
	var access *gorm.DB
	if scope.IsSchoolAdmin() || scope.IsCollegeAdmin() {
		access = applyAwardAuditScope(db, scope, "cd")
	} else {
		access = db.Where(`(`+competitionManagerMatch("cd", "?")+`) OR EXISTS (SELECT 1 FROM award_members am WHERE am.award_id = awards.id AND am.student_id = ? AND am.delete_time IS NULL) OR EXISTS (SELECT 1 FROM registers r WHERE r.id = awards.reg_id AND r.leader_id = ? AND r.delete_time IS NULL)`, uid, uid, uid, uid)
	}
	if scope != nil && canBeAwardAdvisor(scope.RoleCode) {
		codes, err := middleware.UserPermissionCodes(c)
		if err != nil {
			slog.ErrorContext(ctx, "查询指导获奖附件权限失败", "user_id", uid, "error", err)
		} else if slices.Contains(codes, "award:advisor:list") {
			advisor := db.Model(&models.User{}).Select("username").Where("id = ? AND identity_type = 'staff'", uid)
			access = access.Or(advisorAwardRelation, advisor)
		}
	}
	var count int64
	return q.Where(access).Count(&count).Error == nil && count > 0
}

// findCompIDByStoragePath 根据文件物理路径找到关联赛事的 comp_id
// storagePath 如 /static/reg_attachments/202606/md5_originalname
// register 表中存的是下载 URL 如 /api/file/download/competition_work/md5_originalname
func findCompIDByStoragePath(ctx context.Context, storagePath string) uint {
	// 从物理路径提取文件名部分 (md5_originalname)
	idx := strings.LastIndexByte(storagePath, '/')
	if idx < 1 {
		return 0
	}
	fileName := storagePath[idx+1:]
	parts := strings.SplitN(fileName, "_", 2)
	if len(parts) != 2 || len(parts[0]) != 32 {
		return 0
	}
	// 用 md5 hash 模糊匹配 register 中的下载 URL
	var compID uint
	database.DB.WithContext(ctx).Table("registers").
		Select("comp_id").
		Where("attachment_url LIKE ? OR work_attachment_url LIKE ?", "%"+parts[0]+"%", "%"+parts[0]+"%").
		Scan(&compID)
	return compID
}

// isCompManagerForFile 检查用户是否为该文件所属赛事的负责人
func isCompManagerForFile(ctx context.Context, userID uint, storagePath string) bool {
	compID := findCompIDByStoragePath(ctx, storagePath)
	if compID > 0 {
		return isCompManager(ctx, userID, compID)
	}
	// 非 register 关联的文件（如 award_proof），尝试从 awards 表查找
	var count int64
	err := database.DB.WithContext(ctx).Table("awards").
		Joins("JOIN competitions ON competitions.id = awards.comp_id").
		Joins("JOIN comp_directories ON comp_directories.id = competitions.comp_directory_id").
		Where("awards.proof_url LIKE ?", "%"+extractMD5FromPath(storagePath)+"%").
		Where(competitionManagerMatch("comp_directories", "?"), userID, userID).
		Count(&count).Error
	return err == nil && count > 0
}

// isTeamMemberForFile 检查用户是否为使用该文件的团队成员
func isTeamMemberForFile(ctx context.Context, userID uint, storagePath string) bool {
	var count int64
	database.DB.WithContext(ctx).Table("registers").
		Joins("JOIN reg_members ON reg_members.reg_id = registers.id").
		Where("reg_members.user_id = ? AND (registers.attachment_url LIKE ? OR registers.work_attachment_url LIKE ?)", userID, "%"+extractMD5FromPath(storagePath)+"%", "%"+extractMD5FromPath(storagePath)+"%").
		Count(&count)
	return count > 0
}

// extractMD5FromPath 从存储路径中提取 32 位 MD5 哈希
func extractMD5FromPath(storagePath string) string {
	idx := strings.LastIndexByte(storagePath, '/')
	if idx < 1 {
		return ""
	}
	fileName := storagePath[idx+1:]
	parts := strings.SplitN(fileName, "_", 2)
	if len(parts) != 2 || len(parts[0]) != 32 {
		return ""
	}
	return parts[0]
}

// isExpertForFile 检查用户是否是指定评审该文件所属赛事的专家
func isExpertForFile(ctx context.Context, userID uint, storagePath string) bool {
	compID := findCompIDByStoragePath(ctx, storagePath)
	if compID == 0 {
		return false
	}
	var count int64
	database.DB.WithContext(ctx).Table("review_tasks").
		Where("comp_id = ? AND expert_id = ?", compID, userID).
		Count(&count)
	return count > 0
}

// isCompManager 检查用户是否为该赛事的负责人
func isCompManager(ctx context.Context, userID uint, compID uint) bool {
	var count int64
	err := whereCompetitionManager(database.DB.WithContext(ctx).Table("comp_directories"), "comp_directories", userID).
		Where("comp_directories.id = ?", compID).Count(&count).Error
	return err == nil && count > 0
}
