package database

import (
	"CompeManage_backend/models"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (seed *permissionSeed) ensureNoticeManagePermissions() {
	// P0-2/A-1：对存量库生效——先确保权限行存在（InitData 在已有数据时只走 ensure* 路径，
	// 不会执行权限定义列表），再授予三个角色。
	noticeDir, ok := seed.permissions["notice"]
	if !ok {
		seed.err = fmt.Errorf("缺少权限目录 notice")
		return
	}
	seed.addPermission(models.Permission{
		Name: "编辑通知", Code: "notice:update", Type: 3,
		ParentID: noticeDir.ID, Description: "编辑通知",
	})
	noticeManagePerms := []string{"notice:create", "notice:publish", "notice:delete", "notice:update"}
	seed.grantRolePermissionsByCode("competition_manager", noticeManagePerms)
	seed.grantRolePermissionsByCode("college_admin", noticeManagePerms)
	seed.grantRolePermissionsByCode("school_admin", noticeManagePerms)
}

func (seed *permissionSeed) ensureCompetitionCorePermissions() {
	compParent, ok := seed.permissions["comp"]
	if !ok {
		seed.err = fmt.Errorf("缺少权限目录 comp")
		return
	}

	ensurePerm := func(code, name, desc string) {
		seed.addPermission(models.Permission{
			Name:        name,
			Code:        code,
			Type:        3,
			ParentID:    compParent.ID,
			Description: desc,
		})
	}

	ensurePerm("comp:detail", "查看竞赛详情", "查看竞赛详情")
	ensurePerm("comp:update", "编辑竞赛", "更新竞赛信息")

	seed.grantRolePermissionsByCode("school_admin", []string{"comp:detail", "comp:update"})
	seed.grantRolePermissionsByCode("college_admin", []string{"comp:detail"})
	seed.grantRolePermissionsByCode("competition_manager", []string{"comp:detail", "comp:update"})
}

func (seed *permissionSeed) ensureAwardStudentPermissions() {
	awardParent, ok := seed.permissions["award"]
	if !ok {
		seed.err = fmt.Errorf("缺少权限目录 award")
		return
	}

	ensurePerm := func(code, name, desc string) {
		seed.addPermission(models.Permission{
			Name:        name,
			Code:        code,
			Type:        3,
			ParentID:    awardParent.ID,
			Description: desc,
		})
	}

	ensurePerm("award:student:my-list", "查看我的获奖", "学生查看个人获奖申报列表")
	ensurePerm("award:student:supplement", "学生补录获奖", "学生提交获奖补录")
	// 补齐获奖审核权限，对存量库的管理员和赛事负责人均生效。
	// 存量库中 school_admin 的权限是初始化时一次性写入的，新增权限不会自动追加。
	ensurePerm("award:list", "查看获奖赛事列表", "查看获奖赛事列表")
	ensurePerm("award:comp:list", "查看赛事获奖信息", "查看具体赛事的获奖信息")
	ensurePerm("award:audit", "获奖审核", "审核学生获奖申报")
	ensurePerm("award:import", "导入获奖信息", "导入获奖名单和编辑获奖信息")
	ensurePerm("award:advisor:list", "查看指导获奖", "查看本人指导的获奖项目")
	ensurePerm("award:advisor:update", "修改指导获奖", "修改本人指导的待审核或退回填报")
	// 2026-12-01 修改：院级管理员也是老师（会指导学生比赛），可看指导获奖。
	for _, role := range []string{"teacher", "competition_manager", "college_admin"} {
		seed.grantRolePermissionsByCode(role, []string{"award:advisor:list", "award:advisor:update"})
	}

	seed.grantRolePermissionsByCode("student", []string{"award:student:my-list", "award:student:supplement"})
	seed.grantRolePermissionsByCode("school_admin", []string{"award:audit"})
	seed.grantRolePermissionsByCode("college_admin", []string{"award:list", "award:comp:list", "award:audit", "award:import"})
	seed.grantRolePermissionsByCode("competition_manager", []string{"award:list", "award:comp:list", "award:audit", "award:import"})
}

// ensureStudentBrowsePermissions P0-3：对学生角色补齐浏览类只读权限——
// 首页统计/赛事目录/赛事报名调用 GET /api/comp/list 需要 comp:list，
// 报名详情页读取报名配置需要 reg:config:view。学生种子列表此前遗漏，
// 存量库也不会自动追加新权限，导致学生登录首页即触发 403“没有权限访问该资源”。
func (seed *permissionSeed) ensureStudentBrowsePermissions() {
	_, ok := seed.permissions["comp"]
	if !ok {
		seed.err = fmt.Errorf("缺少权限目录 comp")
		return
	}

	seed.grantRolePermissionsByCode("student", []string{"comp:list", "reg:config:view"})
}

func (seed *permissionSeed) ensureDeclarePermissions() {
	declareParent, ok := seed.permissions["declare"]
	if !ok {
		seed.err = fmt.Errorf("缺少权限目录 declare")
		return
	}

	ensurePerm := func(code, name, desc string) {
		seed.addPermission(models.Permission{
			Name:        name,
			Code:        code,
			Type:        3,
			ParentID:    declareParent.ID,
			Description: desc,
		})
	}

	ensurePerm("declare:audited-list", "查看已审核申报", "查看已审核的申报记录")
	ensurePerm("declare:revoke", "撤回申报", "撤回已提交的申报")

	// 存量库补齐申报全流程权限：全新建库分支包含以下权限，老种子库的
	// 院级管理员缺失会导致申报功能整体不可用（创建/提交接口403）。
	ensurePerm("declare:create", "创建申报", "创建新的赛事申报")
	ensurePerm("declare:get", "查看申报详情", "查看申报信息详情")
	ensurePerm("declare:update", "编辑申报", "编辑申报信息")
	ensurePerm("declare:submit", "提交申报", "提交赛事申报")
	ensurePerm("declare:list", "查看我的申报", "查看自己的申报列表")
	ensurePerm("declare:delete", "删除申报", "删除申报信息")
	ensurePerm("declare:pending-list", "查看待审核申报", "查看待审核申报列表")
	ensurePerm("declare:all-declares", "查看所有申报", "查看所有申报信息")

	seed.grantRolePermissionsByCode("school_admin", []string{
		"declare:create", "declare:get", "declare:update", "declare:submit",
		"declare:list", "declare:delete", "declare:pending-list", "declare:all-declares",
		"declare:audited-list", "declare:revoke",
	})
	seed.grantRolePermissionsByCode("college_admin", []string{
		"declare:create", "declare:get", "declare:update", "declare:submit",
		"declare:list", "declare:delete", "declare:pending-list", "declare:all-declares",
		"declare:audited-list", "declare:revoke",
	})
	seed.grantRolePermissionsByCode("competition_manager", []string{
		"declare:get", "declare:list", "declare:pending-list",
		"declare:audited-list", "declare:all-declares",
	})
}

// ensureUserPickerPermissions 补齐"选取用户"入口权限（存量库与全新库同口径）：
// reg:user:list 用于报名选队员与指导教师候选弹窗（/api/reg/user/list）。
// 全量初始化只授予了学生角色，管理员侧团队编辑选择指导教师会 403，此处幂等补齐。
func (seed *permissionSeed) ensureUserPickerPermissions() {
	// 存量库可能连权限行都没有（reg:user:list 后期才加入全量种子），先按目录补齐行
	regSubmitDir, ok := seed.permissions["reg:submit"]
	if !ok {
		seed.err = fmt.Errorf("缺少权限目录 reg:submit")
		return
	}
	seed.addPermission(models.Permission{
		Name: "查看学生列表", Code: "reg:user:list", Type: 3,
		ParentID: regSubmitDir.ID, Description: "选取学生填入报名信息",
	})
	seed.grantRolePermissionsByCode("school_admin", []string{"reg:user:list"})
	seed.grantRolePermissionsByCode("college_admin", []string{"reg:user:list"})
	seed.grantRolePermissionsByCode("competition_manager", []string{"reg:user:list"})
	seed.grantRolePermissionsByCode("student", []string{"reg:user:list"})
}

func (seed *permissionSeed) ensureReviewPermissions() {
	reviewParent, ok := seed.permissions["review"]
	if !ok {
		// 创建 review 目录权限
		reviewParent = models.Permission{
			Name:        "专家评审",
			Code:        "review",
			Type:        1,
			ParentID:    0,
			Description: "专家评审相关功能",
		}
		seed.addPermission(reviewParent)
		if seed.err != nil {
			return
		}
		reviewParent = seed.permissions[reviewParent.Code]
	}

	ensurePerm := func(code, name, desc string) {
		seed.addPermission(models.Permission{
			Name:        name,
			Code:        code,
			Type:        3,
			ParentID:    reviewParent.ID,
			Description: desc,
		})
	}

	// 管理员评审权限
	ensurePerm("review:comp:list", "评审赛事列表", "查看评审赛事列表")
	ensurePerm("review:expert:list", "获取专家列表", "获取可选的评审专家列表")
	ensurePerm("review:task:list", "查看评审任务", "查看评审任务列表")
	ensurePerm("review:task:assign", "分配评审任务", "分配评审专家")
	ensurePerm("review:task:init", "初始化评审任务", "初始化评审任务")
	ensurePerm("review:task:delete", "删除评审任务", "删除评审任务")
	ensurePerm("review:progress", "查看评审进度", "查看评审进度")
	ensurePerm("review:result:list", "查看评审结果", "查看评审结果汇总")
	ensurePerm("review:result:confirm", "确认评审结果", "确认评审结果生成获奖")

	// 专家评审权限
	ensurePerm("review:my:list", "我的评审任务", "查看我的评审任务列表")
	ensurePerm("review:my:works", "待评审作品", "查看待评审作品列表")
	ensurePerm("review:my:work:detail", "作品详情", "查看作品详情")
	ensurePerm("review:my:submit", "提交评审", "提交评审打分")
	ensurePerm("review:my:update", "修改评审", "修改已提交的评审结果")

	// 为已有角色补齐评审权限
	seed.grantRolePermissionsByCode("school_admin", []string{
		"review:comp:list", "review:expert:list", "review:task:list", "review:task:assign",
		"review:task:init", "review:task:delete", "review:progress", "review:result:list",
		"review:result:confirm", "review:my:list", "review:my:works", "review:my:work:detail",
		"review:my:submit", "review:my:update",
	})
	seed.grantRolePermissionsByCode("college_admin", []string{
		"review:comp:list", "review:expert:list", "review:task:list", "review:task:assign",
		"review:task:init", "review:task:delete", "review:progress", "review:result:list",
		"review:result:confirm",
	})
	seed.grantRolePermissionsByCode("competition_manager", []string{
		"review:comp:list", "review:expert:list", "review:task:list", "review:task:assign",
		"review:task:init", "review:task:delete", "review:progress", "review:result:list",
		"review:result:confirm",
	})
	seed.grantRolePermissionsByCode("expert", []string{
		"review:my:list", "review:my:works", "review:my:work:detail", "review:my:submit",
		"review:my:update",
	})
}

func (seed *permissionSeed) ensureUserManagePermissions() {
	permParent, ok := seed.permissions["perm"]
	if !ok {
		seed.err = fmt.Errorf("缺少权限目录 perm")
		return
	}

	definitions := []models.Permission{
		{Name: "查看用户列表", Code: "user:list", Type: 3, ParentID: permParent.ID, Description: "查看系统用户、角色和管理学院"},
		{Name: "分配用户角色", Code: "user:assign_role", Type: 3, ParentID: permParent.ID, Description: "修改用户角色和院管理员管理学院"},
	}
	for _, definition := range definitions {
		seed.addPermission(definition)
	}
	seed.grantRolePermissionsByCode("school_admin", []string{"user:list", "user:assign_role"})
}

// ensureCoreRoles 对存量库补齐缺失的系统角色。
// 历史库可能缺少 teacher 等后加角色，导致用户角色迁移无法解析默认角色。
func (seed *permissionSeed) ensureCoreRoles() {
	roles := []models.Role{
		{RoleName: "校级管理员", RoleCode: "school_admin", Description: "校级系统管理员，拥有所有权限"},
		{RoleName: "院级管理员", RoleCode: "college_admin", Description: "学院管理员，负责用户和审核"},
		{RoleName: "赛事负责人", RoleCode: "competition_manager", Description: "负责发布和审核竞赛，拥有报名配置权限"},
		{RoleName: "老师", RoleCode: "teacher", Description: "教师角色，用于指导学生报名和担任指导老师"},
		{RoleName: "学生", RoleCode: "student", Description: "参与竞赛"},
		{RoleName: "专家", RoleCode: "expert", Description: "评审竞赛"},
		{RoleName: "访客", RoleCode: "guest", Description: "访客角色，仅可浏览"},
	}
	for _, role := range roles {
		if _, ok := seed.roles[role.RoleCode]; ok {
			continue
		}
		if err := seed.db.Create(&role).Error; err != nil {
			seed.err = err
			return
		}
		seed.roles[role.RoleCode] = role.ID
		seed.newRoles[role.ID] = true
	}
	// teacher 角色历史上没有 ensure* 覆盖授权，补齐其权限（幂等）
	seed.grantRolePermissionsByCode("teacher", []string{
		"competition", "registration", "notice",
		"comp", "declare", "reg:submit",
		"comp:list", "comp:detail", "comp:years:list", "manager:list",
		"declare:get", "declare:list",
		"notice:list", "notice:detail",
		"college:list", "upload:file",
	})
}

// ensureSummaryPermissions 对存量库补齐赛事总结权限。
// 总结模块是后加功能：历史库既缺 summary 权限目录也缺 summary:* 权限，
// 导致所有人访问 /api/summary/* 都会 403（权限不足）。
func (seed *permissionSeed) ensureSummaryPermissions() {
	competitionDir, ok := seed.permissions["competition"]
	if !ok {
		seed.err = fmt.Errorf("缺少权限目录 competition")
		return
	}
	summaryDir, ok := seed.permissions["summary"]
	if !ok {
		summaryDir = models.Permission{Name: "赛事总结", Code: "summary", Type: 1, ParentID: competitionDir.ID, Description: "赛事总结填写与归档"}
		seed.addPermission(summaryDir)
		if seed.err != nil {
			return
		}
		summaryDir = seed.permissions[summaryDir.Code]
	}
	for _, def := range []struct{ code, name string }{
		{"summary:list", "查看总结列表"},
		{"summary:detail", "查看总结详情"},
		{"summary:edit", "编辑赛事总结"},
	} {
		seed.addPermission(models.Permission{
			Name: def.name, Code: def.code, Type: 3,
			ParentID: summaryDir.ID, Description: def.name,
		})
	}
	seed.grantRolePermissionsByCode("school_admin", []string{"summary:list", "summary:detail", "summary:edit"})
	seed.grantRolePermissionsByCode("college_admin", []string{"summary:list", "summary:detail"})
	seed.grantRolePermissionsByCode("competition_manager", []string{"summary:list", "summary:detail", "summary:edit"})
}

// InitData 初始化角色、权限和学院。
func InitData() error {
	return withSchemaLock(DB, func(db *gorm.DB) error {
		return db.Transaction(func(tx *gorm.DB) error {
			var count int64
			if err := tx.Unscoped().Model(&models.Permission{}).Count(&count).Error; err != nil {
				return err
			}
			fresh := count == 0
			if fresh {
				if err := seedFreshDatabase(tx); err != nil {
					return err
				}
			}
			return runPermissionSeed(tx, fresh, func(seed *permissionSeed) {
				steps := []func(){seed.ensureNoticeManagePermissions, seed.ensureCompetitionCorePermissions,
					seed.ensureCollegeManagerPermissions, seed.ensureAwardStudentPermissions, seed.ensureStudentBrowsePermissions,
					seed.ensureUserPickerPermissions, seed.ensureUserManagePermissions}
				if !fresh {
					steps = append([]func(){seed.ensureCoreRoles, seed.ensureSummaryPermissions}, steps...)
					steps = append(steps, seed.ensureDeclarePermissions, seed.ensureReviewPermissions)
				}
				for _, step := range steps {
					step()
					if seed.err != nil {
						return
					}
				}
				seed.applyCollegeAdvisorDefaults()
				seed.ensureOperationsRole()
			})
		})
	})
}

// Copy existing grants once. Later starts preserve deliberate permission changes.
func (seed *permissionSeed) ensureOperationsRole() {
	if seed.err != nil {
		return
	}
	school := seed.roles["school_admin"]
	if school == 0 {
		seed.err = fmt.Errorf("缺少校级管理员角色")
		return
	}
	id, exists := seed.roles["operations"]
	if !exists {
		role := models.Role{RoleCode: "operations", RoleName: "运维", Description: "校级管理及系统反馈处理"}
		if seed.err = seed.db.Create(&role).Error; seed.err != nil {
			return
		}
		id = role.ID
		seed.roles[role.RoleCode] = id
	}
	for link := range seed.granted {
		if link.RoleID == school && (!exists || seed.newPermissions[link.PermissionID]) {
			seed.grant(id, link.PermissionID)
		}
	}
}

func seedFreshDatabase(tx *gorm.DB) error {
	// 1. 初始化权限 (Permission) - 按SQL结构构建树形
	// ==========================================

	// --- Level 1: 大分类（顶级父目录）Type=1, ParentID=0 ---
	competitionDir := models.Permission{Name: "竞赛管理", Code: "competition", Type: 1, ParentID: 0, Description: "竞赛、申报、获奖相关功能"}
	registrationDir := models.Permission{Name: "报名管理", Code: "registration", Type: 1, ParentID: 0, Description: "报名配置、审核、提交相关功能"}
	noticeDir := models.Permission{Name: "通知管理", Code: "notice", Type: 1, ParentID: 0, Description: "通知发布和管理功能"}
	systemDir := models.Permission{Name: "系统管理", Code: "system", Type: 1, ParentID: 0, Description: "权限、角色、基础数据管理"}
	reviewDir := models.Permission{Name: "专家评审", Code: "review", Type: 1, ParentID: 0, Description: "专家评审相关功能"}

	if err := tx.Create([]*models.Permission{&competitionDir, &registrationDir, &noticeDir, &systemDir, &reviewDir}).Error; err != nil {
		return err
	}

	// --- Level 2: 子分类（中间层父目录）Type=1(作为目录), ParentID=Level1.ID ---

	// 竞赛管理下的子分类
	compSub := models.Permission{Name: "竞赛目录", Code: "comp", Type: 1, ParentID: competitionDir.ID, Description: "竞赛基础数据管理"}
	declareSub := models.Permission{Name: "赛事申报", Code: "declare", Type: 1, ParentID: competitionDir.ID, Description: "赛事申报审核管理"}
	awardSub := models.Permission{Name: "获奖管理", Code: "award", Type: 1, ParentID: competitionDir.ID, Description: "获奖信息导入和管理"}
	summarySub := models.Permission{Name: "赛事总结", Code: "summary", Type: 1, ParentID: competitionDir.ID, Description: "赛事总结填写与归档"}

	// 报名管理下的子分类
	regConfigSub := models.Permission{Name: "报名配置", Code: "reg:config", Type: 1, ParentID: registrationDir.ID, Description: "报名时间、规则配置"}
	regAuditSub := models.Permission{Name: "报名审核", Code: "reg:audit", Type: 1, ParentID: registrationDir.ID, Description: "报名信息审核"}
	regSubmitSub := models.Permission{Name: "报名提交", Code: "reg:submit", Type: 1, ParentID: registrationDir.ID, Description: "学生报名和作品提交"}

	// 系统管理下的子分类
	permSub := models.Permission{Name: "权限管理", Code: "perm", Type: 1, ParentID: systemDir.ID, Description: "权限和角色配置"}
	basicSub := models.Permission{Name: "基础数据", Code: "basic", Type: 1, ParentID: systemDir.ID, Description: "学院、文件上传等基础数据"}

	if err := tx.Create([]*models.Permission{&compSub, &declareSub, &awardSub, &summarySub, &regConfigSub, &regAuditSub, &regSubmitSub, &permSub, &basicSub}).Error; err != nil {
		return err
	}

	// --- Level 3: 具体权限（叶子节点）Type=3(API/按钮), ParentID=Level2.ID ---
	// 注意：通知管理下的权限直接挂到 noticeDir 下，没有中间层

	perms := []models.Permission{
		// 竞赛目录权限 (parent: compSub)
		{Name: "查看竞赛列表", Code: "comp:list", Type: 3, ParentID: compSub.ID, Description: "查看竞赛目录列表"},
		{Name: "创建竞赛", Code: "comp:create", Type: 3, ParentID: compSub.ID, Description: "创建新的竞赛"},
		{Name: "批量导入竞赛", Code: "comp:batch-import", Type: 3, ParentID: compSub.ID, Description: "批量导入竞赛"},
		{Name: "删除竞赛", Code: "comp:delete", Type: 3, ParentID: compSub.ID, Description: "删除竞赛信息"},
		{Name: "批量删除竞赛", Code: "comp:batch-delete", Type: 3, ParentID: compSub.ID, Description: "批量删除竞赛"},
		{Name: "恢复竞赛", Code: "comp:restore", Type: 3, ParentID: compSub.ID, Description: "恢复已删除的竞赛"},
		{Name: "查看竞赛详情", Code: "comp:detail", Type: 3, ParentID: compSub.ID, Description: "查看竞赛详情"},
		{Name: "编辑竞赛", Code: "comp:update", Type: 3, ParentID: compSub.ID, Description: "更新竞赛信息"},
		{Name: "查看竞赛年份", Code: "comp:years:list", Type: 3, ParentID: compSub.ID, Description: "查看竞赛年份列表"},
		{Name: "查看赛事负责人", Code: "manager:list", Type: 3, ParentID: compSub.ID, Description: "查看赛事负责人列表"},

		// 赛事总结权限 (parent: summarySub)
		{Name: "查看总结列表", Code: "summary:list", Type: 3, ParentID: summarySub.ID, Description: "查看赛事总结列表"},
		{Name: "查看总结详情", Code: "summary:detail", Type: 3, ParentID: summarySub.ID, Description: "查看赛事总结详情"},
		{Name: "编辑赛事总结", Code: "summary:edit", Type: 3, ParentID: summarySub.ID, Description: "填写/归档赛事总结"},

		// 赛事申报权限 (parent: declareSub)
		{Name: "创建申报", Code: "declare:create", Type: 3, ParentID: declareSub.ID, Description: "创建新的赛事申报"},
		{Name: "查看申报详情", Code: "declare:get", Type: 3, ParentID: declareSub.ID, Description: "查看申报信息详情"},
		{Name: "编辑申报", Code: "declare:update", Type: 3, ParentID: declareSub.ID, Description: "编辑申报信息"},
		{Name: "提交申报", Code: "declare:submit", Type: 3, ParentID: declareSub.ID, Description: "提交赛事申报"},
		{Name: "查看我的申报", Code: "declare:list", Type: 3, ParentID: declareSub.ID, Description: "查看自己的申报列表"},
		{Name: "删除申报", Code: "declare:delete", Type: 3, ParentID: declareSub.ID, Description: "删除申报信息"},
		{Name: "查看待审核申报", Code: "declare:pending-list", Type: 3, ParentID: declareSub.ID, Description: "查看待审核申报列表"},
		{Name: "审核申报", Code: "declare:audit", Type: 3, ParentID: declareSub.ID, Description: "审核赛事申报"},
		{Name: "查看已审核申报", Code: "declare:audited-list", Type: 3, ParentID: declareSub.ID, Description: "查看已审核的申报记录"},
		{Name: "撤回申报", Code: "declare:revoke", Type: 3, ParentID: declareSub.ID, Description: "撤回已提交的申报"},
		{Name: "查看所有申报", Code: "declare:all-declares", Type: 3, ParentID: declareSub.ID, Description: "查看所有申报信息"},

		// 获奖管理权限 (parent: awardSub)
		{Name: "查看获奖赛事列表", Code: "award:list", Type: 3, ParentID: awardSub.ID, Description: "查看获奖赛事列表"},
		{Name: "查看赛事获奖信息", Code: "award:comp:list", Type: 3, ParentID: awardSub.ID, Description: "查看具体赛事的获奖信息"},
		{Name: "导入获奖信息", Code: "award:import", Type: 3, ParentID: awardSub.ID, Description: "导入获奖信息"},
		// P0-2/A-2：补齐获奖审核权限（此前 4 个审核路由要求该权限但从未创建，导致所有角色 403）
		{Name: "获奖审核", Code: "award:audit", Type: 3, ParentID: awardSub.ID, Description: "审核学生获奖申报"},
		{Name: "查看我的获奖", Code: "award:student:my-list", Type: 3, ParentID: awardSub.ID, Description: "学生查看个人获奖申报列表"},
		{Name: "学生补录获奖", Code: "award:student:supplement", Type: 3, ParentID: awardSub.ID, Description: "学生提交获奖补录"},

		// 报名配置权限 (parent: regConfigSub)
		{Name: "编辑报名配置", Code: "reg:config:edit", Type: 3, ParentID: regConfigSub.ID, Description: "编辑报名时间和规则配置"},
		{Name: "查看报名配置", Code: "reg:config:view", Type: 3, ParentID: regConfigSub.ID, Description: "查看报名配置"},

		// 报名审核权限 (parent: regAuditSub)
		{Name: "查看报名列表", Code: "reg:audit:list", Type: 3, ParentID: regAuditSub.ID, Description: "查看报名信息列表"},
		{Name: "查看报名详情", Code: "reg:audit:detail", Type: 3, ParentID: regAuditSub.ID, Description: "查看报名详细信息"},
		{Name: "审核报名", Code: "reg:audit:update", Type: 3, ParentID: regAuditSub.ID, Description: "审核报名信息（通过/驳回）"},

		// 报名提交权限 (parent: regSubmitSub)
		{Name: "学生报名", Code: "reg:config:submit", Type: 3, ParentID: regSubmitSub.ID, Description: "学生提交报名信息"},
		{Name: "查看报名状态", Code: "reg:status", Type: 3, ParentID: regSubmitSub.ID, Description: "查看个人报名状态"},
		{Name: "重新提交报名", Code: "reg:resubmit", Type: 3, ParentID: regSubmitSub.ID, Description: "驳回后重新提交报名"},
		{Name: "查看我的报名", Code: "reg:my-reg", Type: 3, ParentID: regSubmitSub.ID, Description: "查看个人报名信息"},
		{Name: "提交作品", Code: "reg:my-reg:submit", Type: 3, ParentID: regSubmitSub.ID, Description: "提交参赛作品"},
		{Name: "查看学生列表", Code: "reg:user:list", Type: 3, ParentID: regSubmitSub.ID, Description: "选取学生填入报名信息"},

		// 通知管理权限 (parent: noticeDir，直接挂在大分类下)
		{Name: "查看通知列表", Code: "notice:list", Type: 3, ParentID: noticeDir.ID, Description: "查看通知列表"},
		{Name: "查看通知详情", Code: "notice:detail", Type: 3, ParentID: noticeDir.ID, Description: "查看通知详细内容"},
		{Name: "创建通知", Code: "notice:create", Type: 3, ParentID: noticeDir.ID, Description: "创建新通知"},
		{Name: "发布通知", Code: "notice:publish", Type: 3, ParentID: noticeDir.ID, Description: "发布通知"},
		{Name: "删除通知", Code: "notice:delete", Type: 3, ParentID: noticeDir.ID, Description: "删除通知"},
		// P0-2/A-1：补齐编辑通知权限（此前路由要求该权限但从未创建，导致所有角色 403）
		{Name: "编辑通知", Code: "notice:update", Type: 3, ParentID: noticeDir.ID, Description: "编辑通知"},

		// 权限管理权限 (parent: permSub)
		{Name: "查看权限列表", Code: "perm:list", Type: 3, ParentID: permSub.ID, Description: "查看系统权限列表"},
		{Name: "查看角色列表", Code: "role:list", Type: 3, ParentID: permSub.ID, Description: "查看系统角色列表"},
		{Name: "分配权限", Code: "perm:assign", Type: 3, ParentID: permSub.ID, Description: "给角色分配权限"},
		{Name: "查看用户列表", Code: "user:list", Type: 3, ParentID: permSub.ID, Description: "查看系统用户、角色和管理学院"},
		{Name: "分配用户角色", Code: "user:assign_role", Type: 3, ParentID: permSub.ID, Description: "修改用户角色和院管理员管理学院"},

		// 基础数据权限 (parent: basicSub)
		{Name: "查看学院列表", Code: "college:list", Type: 3, ParentID: basicSub.ID, Description: "查看学院列表"},
		{Name: "文件上传", Code: "upload:file", Type: 3, ParentID: basicSub.ID, Description: "上传文件"},

		// 专家评审权限 (parent: reviewDir)
		{Name: "评审赛事列表", Code: "review:comp:list", Type: 3, ParentID: reviewDir.ID, Description: "查看评审赛事列表"},
		{Name: "获取专家列表", Code: "review:expert:list", Type: 3, ParentID: reviewDir.ID, Description: "获取可选的评审专家列表"},
		{Name: "查看评审任务", Code: "review:task:list", Type: 3, ParentID: reviewDir.ID, Description: "查看评审任务列表"},
		{Name: "分配评审任务", Code: "review:task:assign", Type: 3, ParentID: reviewDir.ID, Description: "分配评审专家"},
		{Name: "初始化评审任务", Code: "review:task:init", Type: 3, ParentID: reviewDir.ID, Description: "初始化评审任务"},
		{Name: "删除评审任务", Code: "review:task:delete", Type: 3, ParentID: reviewDir.ID, Description: "删除评审任务"},
		{Name: "查看评审进度", Code: "review:progress", Type: 3, ParentID: reviewDir.ID, Description: "查看评审进度"},
		{Name: "查看评审结果", Code: "review:result:list", Type: 3, ParentID: reviewDir.ID, Description: "查看评审结果汇总"},
		{Name: "确认评审结果", Code: "review:result:confirm", Type: 3, ParentID: reviewDir.ID, Description: "确认评审结果生成获奖"},
		{Name: "我的评审任务", Code: "review:my:list", Type: 3, ParentID: reviewDir.ID, Description: "查看我的评审任务列表"},
		{Name: "待评审作品", Code: "review:my:works", Type: 3, ParentID: reviewDir.ID, Description: "查看待评审作品列表"},
		{Name: "作品详情", Code: "review:my:work:detail", Type: 3, ParentID: reviewDir.ID, Description: "查看作品详情"},
		{Name: "提交评审", Code: "review:my:submit", Type: 3, ParentID: reviewDir.ID, Description: "提交评审打分"},
		{Name: "修改评审", Code: "review:my:update", Type: 3, ParentID: reviewDir.ID, Description: "修改已提交的评审结果"},
	}
	if err := tx.Create(&perms).Error; err != nil {
		return err
	}

	// ==========================================
	// 2. 初始化角色 (Role) - 保持不变
	// ==========================================
	schoolAdminRole := models.Role{RoleName: "校级管理员", RoleCode: "school_admin", Description: "校级系统管理员，拥有所有权限"}
	collegeAdminRole := models.Role{RoleName: "院级管理员", RoleCode: "college_admin", Description: "学院管理员，负责用户和审核"}
	competitionManagerRole := models.Role{RoleName: "赛事负责人", RoleCode: "competition_manager", Description: "负责发布和审核竞赛，拥有报名配置权限"}
	teacherRole := models.Role{RoleName: "老师", RoleCode: "teacher", Description: "教师角色，用于指导学生报名和担任指导老师"}
	studentRole := models.Role{RoleName: "学生", RoleCode: "student", Description: "参与竞赛"}
	expertRole := models.Role{RoleName: "专家", RoleCode: "expert", Description: "评审竞赛"}
	guestRole := models.Role{RoleName: "访客", RoleCode: "guest", Description: "访客角色，仅可浏览"}

	if err := tx.Create([]*models.Role{&schoolAdminRole, &collegeAdminRole, &competitionManagerRole, &teacherRole, &studentRole, &expertRole, &guestRole}).Error; err != nil {
		return err
	}

	// ==========================================
	// 3. 关联角色与权限 (Role-Permission) - 按新权限结构更新
	// ==========================================

	// --- A. 校级管理员：给所有权限 ---
	var allPerms []models.Permission
	if err := tx.Find(&allPerms).Error; err != nil {
		return err
	}
	if err := tx.Model(&schoolAdminRole).Association("Permissions").Append(&allPerms); err != nil {
		return err
	}

	// --- B. 院级管理员：竞赛查看、申报审核、报名审核、基础数据查看、专家评审管理 ---
	var collegePerms []models.Permission
	if err := tx.Where("code IN ?", []string{
		// 大分类（目录权限）
		"competition", "registration", "notice", "system", "review",
		// 子分类（目录权限）
		"comp", "declare", "award", "summary", "reg:config", "reg:audit", "basic",
		// 具体权限
		"comp:list", "comp:detail", "comp:years:list", "manager:list",
		"declare:create", "declare:get", "declare:update", "declare:submit", "declare:list", "declare:delete", "declare:pending-list", "declare:audited-list", "declare:revoke", "declare:all-declares",
		"award:list", "award:comp:list", "award:audit", "award:import",
		"summary:list", "summary:detail",
		"reg:config:view",
		"reg:audit:list", "reg:audit:detail", "reg:audit:update",
		"notice:list", "notice:detail", "notice:create", "notice:publish", "notice:delete", "notice:update",
		"college:list",
		// 专家评审管理
		"review:comp:list", "review:expert:list", "review:task:list", "review:task:assign", "review:task:init", "review:task:delete", "review:progress", "review:result:list", "review:result:confirm",
	}).Find(&collegePerms).Error; err != nil {
		return err
	}
	if err := tx.Model(&collegeAdminRole).Association("Permissions").Append(&collegePerms); err != nil {
		return err
	}

	// --- C. 赛事负责人：竞赛目录/赛事申报仅查看，其他模块保持原有权限、专家评审管理 ---
	var managerPerms []models.Permission
	if err := tx.Where("code IN ?", []string{
		// 大分类
		"competition", "registration", "notice", "review",
		// 子分类
		"comp", "declare", "award", "summary", "reg:config", "reg:audit", "reg:submit",
		// 竞赛目录（仅查看）
		"comp:list", "comp:detail", "comp:years:list", "manager:list",
		// 赛事申报（仅查看）
		"declare:get", "declare:list", "declare:pending-list", "declare:audited-list", "declare:all-declares",
		// 获奖管理
		"award:list", "award:comp:list", "award:audit", "award:import",
		// 赛事总结
		"summary:list", "summary:detail", "summary:edit",
		// 报名配置（全权限）
		"reg:config:edit", "reg:config:view",
		// 报名审核（全权限）
		"reg:audit:list", "reg:audit:detail", "reg:audit:update",
		// 通知管理
		"notice:list", "notice:detail", "notice:create", "notice:publish", "notice:delete", "notice:update",
		// 基础数据
		"college:list", "upload:file",
		// 专家评审管理
		"review:comp:list", "review:expert:list", "review:task:list", "review:task:assign", "review:task:init", "review:task:delete", "review:progress", "review:result:list", "review:result:confirm",
	}).Find(&managerPerms).Error; err != nil {
		return err
	}
	if err := tx.Model(&competitionManagerRole).Association("Permissions").Append(&managerPerms); err != nil {
		return err
	}

	// --- D. 老师：可查看竞赛/通知，供指导教师选择使用 ---
	var teacherPerms []models.Permission
	if err := tx.Where("code IN ?", []string{
		// 大分类
		"competition", "registration", "notice",
		// 子分类
		"comp", "declare", "reg:submit",
		// 竞赛查看
		"comp:list", "comp:detail", "comp:years:list", "manager:list",
		// 申报查看
		"declare:get", "declare:list",
		// 通知查看
		"notice:list", "notice:detail",
		// 基础数据
		"college:list", "upload:file",
	}).Find(&teacherPerms).Error; err != nil {
		return err
	}
	if err := tx.Model(&teacherRole).Association("Permissions").Append(&teacherPerms); err != nil {
		return err
	}

	// --- E. 学生：报名提交相关、赛事浏览、通知查看 ---
	var studentPerms []models.Permission
	if err := tx.Where("code IN ?", []string{
		// 大分类
		"competition", "registration", "notice",
		// 子分类
		"comp", "award", "reg:submit", "reg:config",
		// 赛事浏览（首页统计/赛事目录/赛事报名均调用 comp/list）
		"comp:list",
		// 报名提交权限
		"reg:config:submit", "reg:config:view", "reg:status", "reg:resubmit", "reg:my-reg", "reg:my-reg:submit", "reg:user:list",
		// 学生获奖权限
		"award:student:my-list", "award:student:supplement",
		// 通知查看
		"notice:list", "notice:detail",
		// 基础数据
		"college:list", "upload:file",
	}).Find(&studentPerms).Error; err != nil {
		return err
	}
	if err := tx.Model(&studentRole).Association("Permissions").Append(&studentPerms); err != nil {
		return err
	}

	// --- F. 专家：竞赛查看、申报查看、获奖查看、通知查看、专家评审 ---
	var expertPerms []models.Permission
	if err := tx.Where("code IN ?", []string{
		// 大分类
		"competition", "notice", "review",
		// 子分类
		"comp", "declare", "award",
		// 竞赛查看（P2-C：专家不授予 manager:list，避免枚举全体教职工名单）
		"comp:list", "comp:years:list",
		// 申报查看
		"declare:get", "declare:list", "declare:all-declares",
		// 获奖查看
		"award:list", "award:comp:list",
		// 通知查看
		"notice:list", "notice:detail",
		// 专家评审
		"review:my:list", "review:my:works", "review:my:work:detail", "review:my:submit", "review:my:update",
	}).Find(&expertPerms).Error; err != nil {
		return err
	}
	if err := tx.Model(&expertRole).Association("Permissions").Append(&expertPerms); err != nil {
		return err
	}

	// --- G. 访客：无特殊权限 ---
	// 不分配任何权限

	// ==========================================
	// 4. 初始化学院数据
	// ==========================================
	// 初始化学院数据
	colleges := []models.College{
		{ID: 1, Name: "计算机科学与网络工程学院", IsValid: true},
		{ID: 2, Name: "数学学院", IsValid: true},
		{ID: 3, Name: "机械工程学院", IsValid: true},
		{ID: 4, Name: "电子信息工程学院", IsValid: true},
		{ID: 5, Name: "经济管理学院", IsValid: true},
		{ID: 6, Name: "外国语学院", IsValid: true},
		{ID: 7, Name: "法学院", IsValid: true},
		{ID: 8, Name: "艺术学院", IsValid: true},
		{ID: 9, Name: "体育学院", IsValid: true},
		{ID: 10, Name: "生命科学学院", IsValid: true},
	}

	// 已存在的学院可能已由数据同步停用，保留其状态。
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&colleges).Error
}
