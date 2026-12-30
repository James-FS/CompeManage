import { test, expect } from 'playwright-test-coverage'
import * as XLSX from 'xlsx'
import fs from 'node:fs/promises'
import { mockAwardSession } from '../helpers/award-mock.js'
test('团队共享编辑、成员编辑权限和逐学生导出', async ({ page }) => {
  await mockAwardSession(page, 'college_admin')
  await page.goto('/#/award/detail/1')
  await expect(page.getByText('1 项 · 2 获奖人次 · 2 名获奖学生')).toBeVisible()
  await page.getByRole('button', { name: '修改', exact: true }).click()
  const teamDialog = page.getByRole('dialog', { name: '修改获奖信息' })
  await teamDialog.locator('input').first().fill('修改后的项目')
  await teamDialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(page.getByText('修改后的项目', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: /学生甲、学生乙/ }).click()
  const memberDialog = page.getByRole('dialog', { name: '获奖成员', exact: true })
  await expect(memberDialog.getByRole('button', { name: '编辑', exact: true })).toHaveCount(1)
  await memberDialog.getByRole('button', { name: '编辑', exact: true }).click()
  const editDialog = page.getByRole('dialog', { name: '修改成员信息' })
  await editDialog.locator('textarea').fill('已修改备注')
  await editDialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(editDialog).toBeHidden()
  await expect(memberDialog.getByText('已修改备注')).toBeVisible()
  await page.screenshot({ path: 'test-results/award-members.png', fullPage: true })
  await memberDialog.locator('.el-dialog__headerbtn').click()
  const downloadPromise = page.waitForEvent('download')
  await page.getByRole('button', { name: '导出 Excel', exact: true }).click()
  const download = await downloadPromise
  const workbook = XLSX.read(await fs.readFile(await download.path()), { type: 'buffer' })
  const data = XLSX.utils.sheet_to_json(workbook.Sheets[workbook.SheetNames[0]], { header: 1, raw: false })
  expect(data[0]).toContain('所在专业')
  expect(data[0]).not.toContain('承办单位')
  expect(data).toHaveLength(3)
  expect(data[1][1]).toBe('00123')
})

test('更正保留具体获奖日和原版本，遇到重合必须另行确认', async ({ page }) => {
  await mockAwardSession(page)
  const version = '2026-12-01T01:02:03+08:00'
  const saves = []
  await page.route('**/api/award/comp-awards?*', route => route.fulfill({ json: { code: 200, data: {
    list: [{ id: 1, project_name: '已申报项目', award_category: '省级', award_name: '一等奖', award_month: '2026-07',
      award_date: '2026-07-05', update_time: version, can_edit_team: true, members: [], advisors: [] }],
    team_count: 1, student_count: 0,
  } } }))
  await page.route('**/api/award/teams/1', route => {
    const body = route.request().postDataJSON()
    saves.push(body)
    if (body.duplicate_token === 'checked') return route.fulfill({ json: { code: 200 } })
    return route.fulfill({ status: 409, json: { code: 409, error_type: 'award_duplicate', message: '重合成员', data: { token: 'checked' } } })
  })
  await page.goto('/#/award/detail/1')
  await page.getByRole('button', { name: '修改', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '修改获奖信息' })
  await dialog.locator('input').first().fill('项目新名')
  await expect(dialog.locator('.el-date-editor input')).toHaveValue('2026-07-05')
  const save = dialog.getByRole('button', { name: '保存', exact: true })
  await save.click()
  await page.getByRole('button', { name: '暂不保存' }).click()
  await expect(dialog).toBeVisible()
  expect(saves).toHaveLength(1)
  expect(saves[0]).toMatchObject({ project_name: '项目新名', award_date: '2026-07-05', update_time: version })
  expect(saves[0]).not.toHaveProperty('award_month')
  await save.click()
  await page.getByRole('button', { name: '已核实为不同获奖，继续保存' }).click()
  await expect(dialog).toBeHidden()
  expect(saves[2]).toEqual({ ...saves[0], duplicate_token: 'checked' })
})
