package controllers

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"CompeManage_backend/models"

	"gorm.io/gorm"
)

type AwardImportMember struct {
	StudentNumber string `json:"student_id"`
	Name          string `json:"name"`
	College       string `json:"college"`
	Major         string `json:"major"`
	user          models.User
	regID         *uint
}

type AwardImportDuplicate struct {
	Members        []comparisonMember `json:"members,omitempty"`
	ProofURLs      []string           `json:"proof_urls,omitempty"`
	PartialMembers bool               `json:"partial_members,omitempty"`
	Source         string             `json:"source"`
	AwardLevel     string             `json:"award_level"`
	AwardTime      *time.Time         `json:"award_time"`
	UpdatedAt      time.Time          `json:"update_time"`
	CanMerge       bool               `json:"can_merge"`
	ID             uint               `json:"id"`
	ProjectName    string             `json:"project_name"`
	Track          string             `json:"track"`
	Status         string             `json:"status"`
}

type comparisonMember struct {
	Name   string `json:"name"`
	Number string `json:"student_id"`
}

// 仅在调用方确认可查看完整记录后构造，不向范围外的学院返回成员或证明。
func awardForComparison(a models.Award) AwardImportDuplicate {
	item := AwardImportDuplicate{
		ID: a.ID, Source: a.Source, Status: a.Status, ProjectName: a.ProjectName, Track: a.Track,
		AwardLevel: a.AwardLevel, AwardTime: a.AwardTime, UpdatedAt: a.UpdatedAt, ProofURLs: a.ProofAttachments(),
	}
	for _, m := range a.Members {
		item.Members = append(item.Members, comparisonMember{Name: m.Name, Number: m.StudentNumber})
	}
	return item
}

func teamImportStudentNumbers(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return strings.Split(strings.NewReplacer("，", ",", "、", ",").Replace(value), ",")
}

func checkedAwardParticipation(value string, members int64) (string, error) {
	switch strings.TrimSpace(value) {
	case "team", "团体":
		return "team", nil
	case "individual", "个人":
		if members != 1 {
			return "", errors.New("个人赛必须恰好有一名获奖成员，请核对赛制和名单")
		}
		return "individual", nil
	default:
		return "", errors.New("请选择团体或个人赛")
	}
}

func checkAwardImportRowFormat(rows []AwardImportRow, workbook bool) error {
	if len(rows) == 0 {
		return nil
	}
	team := rows[0].MemberStudentIDs != nil
	if workbook && !team {
		return errors.New("请下载团队版模板，将同一队成员的学号填在同一行的成员学号列")
	}
	for _, row := range rows {
		if (row.MemberStudentIDs != nil) != team {
			return errors.New("同一批次须统一使用成员学号格式")
		}
	}
	return nil
}

func awardImportStudentCount(rows []AwardImportRow) int {
	total := 0
	for _, row := range rows {
		if row.MemberStudentIDs == nil {
			total++
		} else {
			total += len(teamImportStudentNumbers(*row.MemberStudentIDs))
		}
	}
	return total
}

func validateAwardImportBatch(tx *gorm.DB, scope *UserAccessScope, compID uint, input []AwardImportRow, requireReg bool) ([]AwardImportRow, int, error) {
	if len(input) == 0 || input[0].MemberStudentIDs == nil {
		return validateAwardRows(tx, compID, input, requireReg)
	}
	flat := make([]AwardImportRow, 0, len(input))
	for _, row := range input {
		flat = append(flat, AwardImportRow{AdvisorUsernames: row.AdvisorUsernames})
		for _, number := range teamImportStudentNumbers(*row.MemberStudentIDs) {
			if number = strings.TrimSpace(number); len(number) <= 50 && number != "" {
				flat = append(flat, AwardImportRow{StudentNumber: number})
			}
		}
	}
	lookup, err := loadAwardImportLookup(tx, compID, flat)
	if err != nil {
		return nil, 0, err
	}
	candidateIDs := map[uint]bool{}
	for _, membership := range lookup.memberships {
		for _, awards := range membership {
			for id := range awards {
				candidateIDs[id] = true
			}
		}
	}
	keys := make([]string, 0, len(input))
	rows := append([]AwardImportRow(nil), input...)
	for i := range rows {
		row := &rows[i]
		row.ImportRowKey = strings.ToLower(strings.TrimSpace(row.ImportRowKey))
		if row.ImportRowKey == "" {
			// Raw workbook uploads can retry the same row without a browser draft ID.
			fields, err := json.Marshal([]any{i, row.RowNumber, *row.MemberStudentIDs, row.ProjectName, row.Track, row.AwardMonth, row.Category, row.AwardName})
			if err != nil {
				return nil, 0, err
			}
			row.ImportRowKey = fmt.Sprintf("%x", sha256.Sum256(fields))
		}
		keys = append(keys, row.ImportRowKey)
	}
	previous := map[string]bool{}
	for start := 0; start < len(keys); start += awardImportBatchSize {
		var found []string
		if err := tx.Model(&models.Award{}).Where("comp_id = ? AND import_row_key IN ?", compID, keys[start:min(start+awardImportBatchSize, len(keys))]).Pluck("import_row_key", &found).Error; err != nil {
			return nil, 0, err
		}
		for _, key := range found {
			previous[key] = true
		}
	}
	ids := make([]uint, 0, len(candidateIDs))
	for id := range candidateIDs {
		ids = append(ids, id)
	}
	mergeable := map[uint]bool{}
	var candidates []models.Award
	for start := 0; start < len(ids); start += awardImportBatchSize {
		var batch []models.Award
		if err := tx.Preload("Members").Where("id IN ? AND status IN ?", ids[start:min(start+awardImportBatchSize, len(ids))], []string{"draft", "approved", "1"}).Find(&batch).Error; err != nil {
			return nil, 0, err
		}
		if scope.IsCollegeAdmin() {
			var allowed []uint
			q := applyAwardAuditScope(awardAuditQuery(tx), scope, "comp_directories")
			if err := q.Where("awards.source = 'supplement' AND awards.id IN ?", ids[start:min(start+awardImportBatchSize, len(ids))]).Pluck("awards.id", &allowed).Error; err != nil {
				return nil, 0, err
			}
			for _, id := range allowed {
				mergeable[id] = true
			}
		}
		candidates = append(candidates, batch...)
	}
	claimed := map[uint]bool{}
	type teamAwardKey struct {
		project, track, month, category, grade, members string
	}
	seen := make(map[teamAwardKey]string, len(rows))
	byStudent := map[uint][]models.Award{}
	hidden := map[uint]bool{}
	for _, award := range candidates {
		hidden[award.ID] = award.Source == "supplement" && scope.IsCollegeAdmin() && !mergeable[award.ID]
		for _, member := range award.Members {
			byStudent[member.StudentID] = append(byStudent[member.StudentID], award)
		}
	}
	for i := range rows {
		row := &rows[i]
		row.SplitGroup, row.OverlapGroup = "", ""
		row.Error, row.StudentError, row.ImportStatus = "", "", ""
		row.Existing, row.Duplicate = false, false
		row.TeamMembers, row.Resolved, row.PossibleDuplicates = nil, nil, nil
		row.mergeTarget = nil
		row.Error = validateTeamImportRow(row, lookup, requireReg)
	}
	checkSplitImportRows(rows, compID, byStudent, previous, hidden)
	checkOverlappingTeams(rows, compID, previous)
	bad := 0
	for i := range rows {
		row := &rows[i]
		if row.Error == "" && previous[row.ImportRowKey] {
			row.Existing = true
		}
		var key teamAwardKey
		if row.Error == "" && !row.Existing {
			ids := make([]uint, len(row.TeamMembers))
			for j, member := range row.TeamMembers {
				ids[j] = member.user.ID
			}
			slices.Sort(ids)
			key = teamAwardKey{row.ProjectName, row.Track, row.AwardMonth, row.Category, row.AwardName, fmt.Sprint(ids)}
			if kind, found := seen[key]; found {
				if row.ParticipationType != "" && row.ParticipationType != kind {
					row.Error = "同一获奖记录的赛制不一致，请核对"
					bad++
				} else {
					row.Duplicate = true
				}
				continue
			}
			matches := map[uint]models.Award{}
			for _, member := range row.TeamMembers {
				for _, award := range byStudent[member.user.ID] {
					matches[award.ID] = award
				}
			}
			for _, award := range matches {
				full := sameTeamImportAward(row, award)
				if full || overlappingImportAward(row, award) {
					canMerge := full && award.Source == "supplement"
					if hidden[award.ID] {
						// 提示可能重复，不向赛事所属学院披露其他学院的申报内容。
						row.PossibleDuplicates = append(row.PossibleDuplicates, AwardImportDuplicate{ID: award.ID, Source: award.Source})
						continue
					}
					if canMerge && row.DuplicateDecision == "merge" && row.MergeAwardID == award.ID && row.MergeVersion != nil && row.MergeVersion.Equal(award.UpdatedAt) {
						row.mergeTarget = &award
					}
					candidate := awardForComparison(award)
					candidate.CanMerge, candidate.PartialMembers = canMerge, !full
					row.PossibleDuplicates = append(row.PossibleDuplicates, candidate)
				}
			}
			sort.Slice(row.PossibleDuplicates, func(i, j int) bool { return row.PossibleDuplicates[i].ID < row.PossibleDuplicates[j].ID })
			candidateIDs := make([]uint, 0, len(row.PossibleDuplicates))
			for _, candidate := range row.PossibleDuplicates {
				candidateIDs = append(candidateIDs, candidate.ID)
			}
			if row.DuplicateDecision != "" && (len(candidateIDs) == 0 || !slices.Equal(candidateIDs, row.DuplicateAwardIDs)) {
				row.DuplicateDecision, row.DuplicateAwardIDs = "", nil
				row.Error = "相似获奖记录已变化，请重新核对后提交"
			} else if len(candidateIDs) > 0 {
				switch row.DuplicateDecision {
				case "keep":
					row.Existing = true
				case "merge":
					if row.mergeTarget == nil {
						row.Error = "合并目标已变化或无权合并，请重新选择学生申报"
						row.DuplicateDecision = ""
					} else if claimed[row.MergeAwardID] {
						row.Error = "同一学生申报只能合并一次"
					}
				case "new":
				default:
					row.Error = "发现可能重复的获奖记录，请核对后选择处理方式"
				}
			}
		}
		if row.Error == "" && !row.Existing {
			value := row.ParticipationType
			if strings.TrimSpace(value) == "" && len(row.TeamMembers) > 1 {
				value = "team"
			}
			kind, err := checkedAwardParticipation(value, int64(len(row.TeamMembers)))
			if err != nil {
				row.Error = err.Error()
			} else if row.mergeTarget != nil && row.mergeTarget.ParticipationType != "" && row.mergeTarget.ParticipationType != kind {
				row.Error = "填写的赛制与原申报不一致，请核对后再合并"
			} else {
				row.ParticipationType = kind
				if row.mergeTarget != nil {
					claimed[row.MergeAwardID] = true
				}
			}
		}
		if row.Error != "" {
			bad++
		} else if !row.Existing {
			previous[row.ImportRowKey] = true
			seen[key] = row.ParticipationType
		}
	}
	return rows, bad, nil
}

func validateTeamImportRow(row *AwardImportRow, lookup *awardImportLookup, requireReg bool) string {
	row.ProjectName, row.Track = strings.TrimSpace(row.ProjectName), strings.TrimSpace(row.Track)
	seen := map[uint]bool{}
	for _, raw := range teamImportStudentNumbers(*row.MemberStudentIDs) {
		number := strings.TrimSpace(raw)
		if number == "" || len(number) > 50 {
			row.StudentError = "成员学号无效"
			break
		}
		user, ok := lookup.users[number]
		if !ok {
			row.StudentError = fmt.Sprintf("学号 %s 不存在或不是学生账号", number)
			break
		}
		if seen[user.ID] {
			row.StudentError = fmt.Sprintf("本行学号 %s 重复", number)
			break
		}
		seen[user.ID] = true
		member := AwardImportMember{StudentNumber: user.Username, Name: user.Realname, College: user.College, Major: user.Major, user: user}
		registrations := lookup.registrations[user.ID]
		if requireReg && len(registrations) == 0 {
			row.StudentError = fmt.Sprintf("学号 %s 未找到目标赛事审核通过的报名", number)
			break
		}
		if len(registrations) == 1 {
			for id := range registrations {
				member.regID = &id
			}
		}
		row.TeamMembers = append(row.TeamMembers, member)
	}
	if row.StudentError == "" && len(row.TeamMembers) == 0 {
		row.StudentError = "请填写成员学号"
	}
	if row.StudentError != "" {
		return row.StudentError
	}
	if strings.TrimSpace(row.ParticipationType) != "" {
		kind, err := checkedAwardParticipation(row.ParticipationType, int64(len(row.TeamMembers)))
		if err != nil {
			return err.Error()
		}
		row.ParticipationType = kind
	}
	if utf8.RuneCountInString(row.ProjectName) > 255 || utf8.RuneCountInString(row.Track) > 255 || utf8.RuneCountInString(row.AwardName) > 100 || utf8.RuneCountInString(row.Remark) > 2000 || len(row.ImportRowKey) > 64 {
		return "项目、赛道、奖项或备注超出长度限制，或导入行标识无效"
	}
	category, err := normalizeAwardCategory(row.Category)
	if err != nil {
		return err.Error()
	}
	name, err := normalizeAwardName(row.AwardName)
	if err != nil {
		return err.Error()
	}
	month, err := parseAwardImportDate(row.AwardMonth)
	if err != nil {
		return err.Error()
	}
	row.Category, row.AwardName, row.AwardMonth = category, name, month.Format("2006-01")
	row.AdvisorUsernames, row.AdvisorColleges = normalizeAdvisorList(row.AdvisorUsernames), normalizeAdvisorList(row.AdvisorColleges)
	if row.AdvisorUsernames != "" {
		row.Resolved, err = resolveAwardAdvisorsWithLookup(row.AdvisorUsernames, row.AdvisorColleges, lookup.teacher)
		if err != nil {
			return err.Error()
		}
	}
	return ""
}

// 同一次导入可能把一支队伍拆成多行。相同项目也可能是个人赛，必须由导入人选择。
func checkSplitImportRows(rows []AwardImportRow, compID uint, byStudent map[uint][]models.Award, previous map[string]bool, hidden map[uint]bool) {
	teams := map[uint][]int{}
	for i, r := range rows {
		if r.Error == "" && !previous[r.ImportRowKey] && len(r.TeamMembers) > 1 {
			for _, m := range r.TeamMembers {
				teams[m.user.ID] = append(teams[m.user.ID], i)
			}
		}
	}
	type groupKey struct{ project, track, month, category, grade, teachers string }
	groups := map[groupKey][]int{}
	for i, r := range rows {
		if r.Error != "" || previous[r.ImportRowKey] || len(r.TeamMembers) != 1 || r.ProjectName == "" {
			continue
		}
		for _, j := range teams[r.TeamMembers[0].user.ID] {
			t := &rows[j]
			if awardProjectHint(t.ProjectName) == awardProjectHint(r.ProjectName) && t.AwardMonth == r.AwardMonth && t.Category == r.Category && t.AwardName == r.AwardName &&
				(t.Track == "" || r.Track == "" || t.Track == r.Track) {
				rows[i].Error = "该学生也在本批团队行中，请核对并移除重复的个人行，独立获奖请另行提交"
				break
			}
		}
		if rows[i].Error != "" {
			continue
		}
		teachers := make([]string, len(r.Resolved))
		for j, adv := range r.Resolved {
			teachers[j] = adv.Username
		}
		slices.Sort(teachers)
		key := groupKey{awardProjectHint(r.ProjectName), r.Track, r.AwardMonth, r.Category, r.AwardName, strings.Join(teachers, " ")}
		groups[key] = append(groups[key], i)
	}
	for key, indices := range groups {
		if len(indices) < 2 {
			continue
		}
		students := make([]uint, 0, len(indices))
		for _, i := range indices {
			students = append(students, rows[i].TeamMembers[0].user.ID)
		}
		slices.Sort(students)
		students = slices.Compact(students)
		if len(students) < 2 {
			continue
		}
		token := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%#v:%v", compID, key, students))))
		confirmed := true
		for _, i := range indices {
			if rows[i].SeparateGroup != token {
				confirmed = false
				break
			}
		}
		if confirmed {
			for _, i := range indices {
				if rows[i].ParticipationType == "" {
					rows[i].ParticipationType = "individual"
				} else if rows[i].ParticipationType != "individual" {
					rows[i].Error = "已选择按个人分别导入，请核对团体或个人赛"
				}
			}
			continue
		}
		message := fmt.Sprintf("发现同项目同奖项的 %d 名学生分行填写，请核对是否为同一团队", len(students))
		for _, a := range byStudent[students[0]] {
			if hidden[a.ID] || len(a.Members) != len(students) || !overlappingImportAward(&rows[indices[0]], a) {
				continue
			}
			members := make([]uint, len(a.Members))
			for j, m := range a.Members {
				members[j] = m.StudentID
			}
			slices.Sort(members)
			if slices.Equal(students, members) {
				message += "。合并后成员与已有团队完全一致，请优先核对已有记录"
				break
			}
		}
		for _, i := range indices {
			rows[i].SeparateGroup = ""
			rows[i].SplitGroup = token
			rows[i].Error = message
		}
	}
}

// 两条多人行也可能包含同一批学生。只暂停实际交叉的团队，完全相同的行仍走原有跳过逻辑。
func checkOverlappingTeams(rows []AwardImportRow, compID uint, previous map[string]bool) {
	type key struct{ project, month, category, grade string }
	type entry struct {
		index  int
		roster string
	}
	byStudent := map[uint][]entry{}
	keys := make([]key, len(rows))
	conflict := make([]bool, len(rows))
	for i, r := range rows {
		if r.Error != "" || previous[r.ImportRowKey] || len(r.TeamMembers) < 2 {
			continue
		}
		keys[i] = key{awardProjectHint(r.ProjectName), r.AwardMonth, r.Category, r.AwardName}
		ids := make([]uint, len(r.TeamMembers))
		for j, m := range r.TeamMembers {
			ids[j] = m.user.ID
		}
		slices.Sort(ids)
		current := entry{i, fmt.Sprint(ids)}
		for _, id := range ids {
			for _, other := range byStudent[id] {
				j := other.index
				if keys[i] != keys[j] || (r.Track != "" && rows[j].Track != "" && r.Track != rows[j].Track) {
					continue
				}
				if current.roster == other.roster && r.Track == rows[j].Track && r.ProjectName == rows[j].ProjectName {
					continue
				}
				conflict[i], conflict[j] = true, true
			}
			byStudent[id] = append(byStudent[id], current)
		}
	}
	groups := map[key][]int{}
	for i, overlap := range conflict {
		if overlap {
			groups[keys[i]] = append(groups[keys[i]], i)
		}
	}
	for k, indices := range groups {
		h := sha256.New()
		fmt.Fprintf(h, "%d:%#v", compID, k)
		for _, i := range indices {
			r := &rows[i]
			fmt.Fprintf(h, "|%q:%q:%q", r.ProjectName, r.Track, *r.MemberStudentIDs)
		}
		token := fmt.Sprintf("%x", h.Sum(nil))
		if !slices.ContainsFunc(indices, func(i int) bool { return rows[i].SeparateGroup != token }) {
			continue
		}
		for _, i := range indices {
			rows[i].OverlapGroup = token
			rows[i].SeparateGroup = ""
			rows[i].Error = "本批多支团队的获奖信息相近且成员重合，请核对名单，删除重复行或确认属于不同获奖"
		}
	}
}

// 上游已按成员关联候选。即使只重合部分成员，也要提示，不能用单人行覆盖团队。
func overlappingImportAward(row *AwardImportRow, a models.Award) bool {
	if a.AwardTime == nil || a.AwardTime.Format("2006-01") != row.AwardMonth || awardProjectHint(a.ProjectName) != awardProjectHint(row.ProjectName) ||
		(a.Track != "" && row.Track != "" && a.Track != row.Track) {
		return false
	}
	category := awardExportCategory(a.AwardCategory, a.AwardLevel)
	return category == row.Category && awardGradeHint(a.AwardName, a.AwardLevel) == row.AwardName
}

func sameTeamImportAward(row *AwardImportRow, award models.Award) bool {
	if len(award.Members) != len(row.TeamMembers) {
		return false
	}
	// 学生填写的月份、赛道和奖项都可能需要老师更正，只有完整成员相同才允许人工确认。
	if award.Source != "supplement" {
		if award.AwardTime == nil || award.AwardTime.Format("2006-01") != row.AwardMonth ||
			(award.Track != "" && row.Track != "" && award.Track != row.Track) {
			return false
		}
		if awardExportCategory(award.AwardCategory, award.AwardLevel) != row.Category || awardGradeHint(award.AwardName, award.AwardLevel) != row.AwardName {
			return false
		}
	}
	memberIDs := make(map[uint]bool, len(award.Members))
	for _, member := range award.Members {
		memberIDs[member.StudentID] = true
	}
	for _, member := range row.TeamMembers {
		if !memberIDs[member.user.ID] {
			return false
		}
	}
	return true
}

func writeAwardImportBatch(tx *gorm.DB, scope *UserAccessScope, compID uint, rows []AwardImportRow) (created, existing, teams int, err error) {
	if len(rows) == 0 || rows[0].MemberStudentIDs == nil {
		return writeAwardImportRows(tx, scope, compID, rows)
	}
	now := tx.NowFunc()
	awards := make([]models.Award, 0, len(rows))
	newRows := make([]AwardImportRow, 0, len(rows))
	merged := 0
	enableTracks := false
	for _, row := range rows {
		if row.Error != "" {
			continue
		}
		if row.Existing || row.Duplicate {
			existing++
			continue
		}
		month, err := parseAwardImportDate(row.AwardMonth)
		if err != nil {
			return 0, 0, 0, err
		}
		enableTracks = enableTracks || row.Track != ""
		if row.mergeTarget != nil {
			if err := mergeStudentAward(tx, scope, row, month, now); err != nil {
				return 0, 0, 0, err
			}
			merged++
			continue
		}
		advisorInfo := "[]"
		if len(row.Resolved) != 0 {
			advisorInfo = advisorsMirrorJSON(row.Resolved)
		}
		awards = append(awards, models.Award{CompID: compID, ParticipationType: row.ParticipationType, ProjectName: row.ProjectName, Track: row.Track, ImportRowKey: &row.ImportRowKey, MembersMigrated: true, AwardCategory: row.Category, AwardName: row.AwardName, AwardLevel: row.Category + row.AwardName, AwardTime: &month, Status: "approved", Source: "import", AuditTime: &now, LevelRank: 99, AdvisorInfo: advisorInfo})
		newRows = append(newRows, row)
	}
	if len(awards) > 0 {
		if err = tx.CreateInBatches(&awards, awardImportBatchSize).Error; err != nil {
			return
		}
		members, advisors := []models.AwardMember{}, []models.AwardAdvisor{}
		regIDs, seenRegs := []uint{}, map[uint]bool{}
		for i, row := range newRows {
			id := awards[i].ID
			for _, member := range row.TeamMembers {
				record := models.AwardMember{AwardID: id, StudentID: member.user.ID, RegID: member.regID, Name: member.Name, StudentNumber: member.StudentNumber, College: member.College, Major: member.Major, Remark: row.Remark, SubmittedCollegeID: scope.ManagedCollegeID, SubmittedBy: &scope.UserID}
				if member.user.ClassName != nil {
					record.Class = *member.user.ClassName
				}
				members = append(members, record)
				if member.regID != nil && !seenRegs[*member.regID] {
					seenRegs[*member.regID] = true
					regIDs = append(regIDs, *member.regID)
				}
			}
			for order, pair := range row.Resolved {
				advisors = append(advisors, models.AwardAdvisor{AwardID: id, Username: pair.Username, Name: pair.Name, College: pair.College, Sort: order})
			}
		}
		if err = tx.CreateInBatches(&members, awardImportBatchSize).Error; err != nil {
			return
		}
		if len(advisors) > 0 {
			if err = tx.CreateInBatches(&advisors, awardImportBatchSize).Error; err != nil {
				return
			}
		}
		if err = markImportedAwardRegistrations(tx, compID, regIDs); err != nil {
			return
		}
	}
	if enableTracks {
		err = tx.Model(&models.CompDirectory{}).Where("id = ?", compID).Update("award_tracks_enabled", true).Error
		if err != nil {
			return
		}
	}
	return len(awards) + merged, existing, len(awards) + merged, nil
}

// 在原申报上确认导入信息，保留成员、证明和变更记录。导入不代表证明通过。
func mergeStudentAward(tx *gorm.DB, scope *UserAccessScope, row AwardImportRow, month, now time.Time) error {
	a := *row.mergeTarget
	before := awardEditSnapshot(a)
	proofStatus := awardProofStatus(a)
	updates := map[string]any{
		"source": "import", "status": "approved", "import_row_key": row.ImportRowKey, "project_key": nil,
		"project_name": row.ProjectName, "track": row.Track, "participation_type": row.ParticipationType,
		"award_category": row.Category, "award_name": row.AwardName, "award_level": row.Category + row.AwardName,
		"audit_time": now, "auditor_id": scope.UserID, "proof_status": proofStatus,
	}
	// 同月导入没有更精确的日期，保留申报中的实际获奖日。
	if a.AwardTime == nil || a.AwardTime.Format("2006-01") != row.AwardMonth {
		updates["award_time"] = month
	}
	if proofStatus == "approved" {
		updates["proof_auditor_id"], updates["proof_audit_time"] = a.AuditorID, a.AuditTime
	}
	if len(row.Resolved) > 0 {
		updates["advisor_info"] = advisorsMirrorJSON(row.Resolved)
	}
	q := tx.Model(&models.Award{}).Where("id = ? AND source = 'supplement' AND status = ? AND update_time = ?", a.ID, a.Status, a.UpdatedAt)
	result := applyAwardAuditUpdateScope(q, tx, scope).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errAwardSubmissionChanged
	}
	if len(row.Resolved) > 0 {
		if err := saveStudentAwardAdvisors(tx, a.ID, row.Resolved); err != nil {
			return err
		}
	}
	if err := updateSingleAwardSupplement(tx, a.RegID, a.ID, 4, ""); err != nil {
		return err
	}
	var operator models.User
	if err := tx.Select("realname").First(&operator, scope.UserID).Error; err != nil {
		return err
	}
	if err := tx.First(&a, a.ID).Error; err != nil {
		return err
	}
	return tx.Create(&models.AwardChange{AwardID: a.ID, OperatorID: scope.UserID, OperatorName: operator.Realname, Before: before, After: awardEditSnapshot(a)}).Error
}
