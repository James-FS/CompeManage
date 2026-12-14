package database

import (
	"CompeManage_backend/models"
	"fmt"
)

// 仅新建权限时赋予院管理员，保留人工撤权。
func (seed *permissionSeed) ensureCollegeManagerPermissions() {
	roleID, ok := seed.roles["college_admin"]
	if !ok {
		seed.err = fmt.Errorf("缺少院管理员角色")
		return
	}
	for _, item := range []struct{ Code, Name, Parent, Description string }{
		{"comp:update:own", "编辑本人负责的赛事", "comp", "限本人负责且处于授权范围内的赛事"},
		{"reg:config:edit:own", "配置本人负责的赛事报名", "reg:config", "限本人负责且处于授权范围内的赛事"},
		{"summary:edit:own", "填写本人负责的赛事总结", "summary", "限本人负责且处于授权范围内的赛事"},
		{"comp:update:source", "编辑本院来源的赛事", "comp", "限项目来源为管理学院的赛事"},
		{"reg:config:edit:source", "配置本院来源赛事的报名", "reg:config", "限项目来源为管理学院的赛事"},
		{"summary:edit:source", "填写本院来源赛事的总结", "summary", "限项目来源为管理学院的赛事"},
		{"declare:audit:source", "审核本院来源的赛事申报", "declare", "限项目来源为管理学院的赛事申报"},
	} {

		if _, exists := seed.permissions[item.Code]; exists {
			continue
		}
		parent, ok := seed.permissions[item.Parent]
		if !ok {
			seed.err = fmt.Errorf("缺少权限目录 %s", item.Parent)
			return
		}
		seed.addPermission(models.Permission{Name: item.Name, Code: item.Code, Type: 3, ParentID: parent.ID, Description: item.Description})
		if seed.err != nil {
			return
		}
		seed.grant(roleID, seed.permissions[item.Code].ID)
	}
}
