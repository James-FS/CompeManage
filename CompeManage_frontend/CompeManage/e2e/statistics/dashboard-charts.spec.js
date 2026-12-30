import { test, expect } from 'playwright-test-coverage'

// statistics/dashboard.vue 定向覆盖：
// 后端总览、赛事明细分页与排名、筛选联动和导出上报

async function setup(page, opts = {}) {
  const requests = []
  await page.addInitScript(() => {
    localStorage.setItem('token', 'dashboard-charts-test')
    localStorage.setItem('role', 'school_admin')
    localStorage.setItem('userInfo', JSON.stringify({ id: 1, name: '管理员', username: 'T2023001' }))
  })
  await page.route((url) => url.pathname.startsWith('/api/'), async (route) => {
    const req = route.request(), url = new URL(req.url())
    const p = url.pathname
    requests.push(url)
    let data = []
    if (p === '/api/statistics/dashboard') {
      const year = url.searchParams.get('year')
      if (opts.beforeOverview) await opts.beforeOverview(year)
      if (!opts.overviewFail && !opts.failOverviewYear?.(url.searchParams.get('year'))) {
        const months = Number(url.searchParams.get('months'))
        data = {
          summary: {
            total_competitions: 10, total_registrations: 40, pending_audits: 3, total_awards: opts.awardsByYear?.[year] ?? 8,
            total_award_students: 12, unique_award_students: 9,
            registration_pass_rate: 72.5, summary_archive_rate: opts.todo ? 0 : 40,
            ended_competitions: opts.todo ? 0 : 5,
          },
          award_categories: {
            国家级: { teams: 2, students: 3 },
            省部级: { teams: 3, students: 5 },
            省级: { teams: 2, students: 3 },
            校级: { teams: 1, students: 1 },
          },
          distributions: {
            level: [{ name: '校级', value: 4 }, { name: '省级', value: 6 }, { name: '国家级', value: 1 }],
            college: [{ name: '计算机学院', value: 20 }, { name: '数学学院', value: 15 }],
          },
          trend: {
            months: Array.from({ length: months }, (_, i) => `2026-${String(i + 1).padStart(2, '0')}`),
            registrations: Array(months).fill(3), awards: Array(months).fill(2),
          },
          funnel: [{ name: '已申报', value: 12 }, { name: '已报名', value: 40 }],
          todos: [opts.todo || { title: '赛事申报待审核', value: 3, path: '/competition/audit' }],
          competition_colleges: ['外语学院', '未知学院'],
        }
      } else {
        await route.fulfill({ json: { code: 200, message: 'success' } })
        return
      }
    }
    if (p === '/api/statistics/dashboard/competitions') {
      const params = url.searchParams
      const ranking = params.get('ranking') === 'true'
      if (!ranking && opts.failDetailYear?.(params.get('year'))) {
        await route.fulfill({ status: 500, json: { code: 500, message: '赛事明细加载失败' } })
        return
      }
      const source = opts.many ? Array.from({ length: 12 }, (_, index) => ({
        id: index + 1, comp_name: `统计赛事 ${index + 1}`, comp_level: '校级', award_count: 12 - index,
      })) : [
        { id: 1, comp_name: '数学建模竞赛', comp_level: '省级', college_name: '数学学院', reg_count: 20, award_count: 5 },
        { id: 2, comp_name: '程序设计大赛', comp_level: '国家级', college_name: '计算机学院', reg_count: 10, award_count: 3 },
        { id: 3, comp_name: '英语演讲赛', comp_level: '校级', college_name: '外语学院', reg_count: 5, award_count: 0 },
      ]
      const list = source.filter(row =>
        (!ranking || row.award_count > 0) &&
        (!params.get('name') || row.comp_name.includes(params.get('name'))) &&
        (!params.get('level') || row.comp_level === params.get('level')) &&
        (!params.get('college') || row.college_name === params.get('college')))
      const current = Number(params.get('page') || '1')
      const size = Number(params.get('page_size'))
      data = { list: list.slice((current - 1) * size, current * size), total: list.length }
    }
    if (p === '/api/college/list') data = [{ id: 4, name: '计算机学院' }, { id: 5, name: '数学学院' }]
    if (['/api/reg/list', '/api/award/audit/list', '/api/summary/list'].includes(p)) data = { list: [], total: 0 }
    if (p === '/api/award/export/report') {
      if (opts.exportJsonError) {
        await route.fulfill({ json: { code: 500, message: '导出服务不可用' } })
        return
      }
      if (opts.exportNetworkFail) {
        await route.abort('failed')
        return
      }
      await route.fulfill({
        status: 200,
        headers: { 'content-type': 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' },
        body: Buffer.from('PK-mock-xlsx'),
      })
      return
    }
    await route.fulfill({ json: { code: 200, message: 'success', data } })
  })
  await page.goto('/#/statistics/dashboard')
  if (!opts.overviewFail) await expect(page.locator('.stat-cards')).toBeVisible()
  return requests
}

function statValue(page, label) {
  return page.locator('.stat-card').filter({ hasText: label }).locator('.value')
}

// ==================== 聚合口径 ====================

test('聚合口径：summary/分布/趋势/漏斗渲染与卡片数值', async ({ page }) => {
  await setup(page, { aggregate: true })
  await expect(statValue(page, '赛事总数')).toHaveText('10')
  await expect(statValue(page, '普通报名记录')).toHaveText('40')
  await expect(statValue(page, '待审核项')).toHaveText('3')
  await expect(statValue(page, '已通过获奖项目')).toHaveText('8')
  await expect(page.locator('.award-totals')).toContainText('去重获奖学生 9 人')
  await expect(statValue(page, '报名通过率')).toHaveText('72.5%')
  // 分布、学院、趋势和排名四张图都完成初始化。
  await expect(page.locator('.chart-row canvas')).toHaveCount(4)
  // 聚合口径的明细表
  await expect(page.getByText('数学建模竞赛')).toBeVisible()
  await expect(page.getByText('赛事申报待审核')).toBeVisible()
})

// ==================== 本地聚合回退口径 ====================

for (const [title, path, endpoint] of [
  ['报名待审核', '/register/audit?status=0', '/api/reg/list'],
  ['获奖待审核', '/award/audit?source=supplement&status=0', '/api/award/audit/list'],
  ['导入证明待审核', '/award/audit?source=proof&status=0', '/api/award/audit/list'],
  ['总结待归档', '/summary/summary-list?summary_status=0', '/api/summary/list'],
]) {
  test(title + '直达待办筛选，不恢复旧搜索', async ({ page }) => {
    await page.addInitScript(() => sessionStorage.setItem('awardAuditListState', JSON.stringify({ page: 4, keyword: '旧筛选', status: 1 })))
    const requests = await setup(page, { todo: { title, path, value: 3 } })
    await expect(page.getByText('暂无可归档赛事')).toBeVisible()
    await page.locator('.todo-item').filter({ hasText: title }).getByRole('button', { name: '去处理' }).click()
    await expect.poll(() => requests.some(r => r.pathname === endpoint)).toBeTruthy()
    const sent = requests.find(r => r.pathname === endpoint).searchParams
    for (const [k, v] of new URLSearchParams(path.split('?')[1])) expect(sent.get(k)).toBe(v)
    expect(sent.get('keyword')).not.toBe('旧筛选')
    expect(sent.get('year')).toBeFalsy()
    expect(sent.get('page')).toBe('1')
  })
}

test('总览失败时提示错误，保持对明细的独立读取', async ({ page }) => {
  const requests = await setup(page, { overviewFail: true })
  await expect(page.getByText('统计总览加载失败')).toBeVisible()
  await expect(page.getByText('数学建模竞赛')).toBeVisible()
  expect(requests.some(url => ['/api/comp/list', '/api/reg/list', '/api/award/audit/list'].includes(url.pathname))).toBe(false)
})

test('切年失败隐藏旧总览和旧明细，重试后恢复导出', async ({ page }) => {
  let fail = true
  const year = String(new Date().getFullYear() - 1)
  const shouldFail = value => fail && value === year
  const requests = await setup(page, { failOverviewYear: shouldFail, failDetailYear: shouldFail })
  const picker = page.getByPlaceholder('全部获奖年份')
  await picker.fill(year)
  await picker.press('Enter')
  await picker.blur()
  await expect(page.getByText('统计总览加载失败')).toBeVisible()
  await expect(page.getByText('赛事明细加载失败', { exact: true })).toBeVisible()
  await expect(page.locator('.stat-cards')).toBeHidden()
  await expect(page.locator('.award-totals')).toBeHidden()
  await expect(page.getByRole('button', { name: '获奖明细' })).toHaveCount(0)
  const exportButton = page.getByRole('button', { name: /导出上报Excel/ })
  await expect(exportButton).toBeDisabled()
  fail = false
  await page.locator('.el-alert').filter({ hasText: '统计总览加载失败' }).getByRole('button', { name: '重试' }).click()
  await page.locator('.el-table__empty-block').getByRole('button', { name: '重试' }).click()
  await expect(page.locator('.stat-cards')).toBeVisible()
  await expect(exportButton).toBeEnabled()
  await page.locator('.el-select').filter({ hasText: '按所属单位筛选' }).click()
  await expect(page.getByRole('option', { name: '外语学院' })).toBeVisible()
  await page.getByRole('option', { name: '负责人单位未填' }).click()
  await expect.poll(() => requests.some(url => url.searchParams.get('college') === '-')).toBeTruthy()
})

test('后返回的旧年份总览不会覆盖当前年份', async ({ page }) => {
  const previous = String(new Date().getFullYear() - 1)
  const selected = String(new Date().getFullYear() - 2)
  let release
  const holdPrevious = new Promise(resolve => { release = resolve })
  const requests = await setup(page, {
    beforeOverview: year => year === previous ? holdPrevious : undefined,
    awardsByYear: { [previous]: 38, [selected]: 25 },
  })
  const picker = page.getByPlaceholder('全部获奖年份')
  const chooseYear = async year => {
    await picker.fill(year)
    await picker.press('Enter')
    await picker.blur()
  }
  try {
    await chooseYear(previous)
    await expect.poll(() => requests.some(url => url.pathname === '/api/statistics/dashboard' && url.searchParams.get('year') === previous)).toBeTruthy()
    await chooseYear(selected)
    await expect(statValue(page, '已通过获奖项目')).toHaveText('25')
    const lateResponse = page.waitForResponse(response => {
      const { pathname, searchParams } = new URL(response.url())
      return pathname === '/api/statistics/dashboard' && searchParams.get('year') === previous
    })
    release()
    await lateResponse
    await expect(statValue(page, '已通过获奖项目')).toHaveText('25')
  } finally {
    release()
  }
})

// ==================== 明细筛选联动 ====================

test('明细统计筛选：名称、级别和学院', async ({ page }) => {
  await setup(page, { aggregate: true })
  const table = page.locator('.el-table__body tr')

  // 名称筛选
  await page.getByPlaceholder('按赛事名称筛选').fill('数学')
  await expect(table).toHaveCount(1)
  await expect(table.first()).toContainText('数学建模竞赛')

  // 级别筛选（叠加已有的名称条件会空 → 先清名称）
  await page.getByPlaceholder('按赛事名称筛选').fill('')
  await page.getByText('按级别筛选', { exact: true }).click()
  await page.getByRole('option', { name: '国家级' }).click()
  await expect(table).toHaveCount(1)
  await expect(table.first()).toContainText('程序设计大赛')

  // 学院筛选（与级别组合）
  await page.locator('.el-select').filter({ hasText: '按所属单位筛选' }).click()
  await page.getByRole('option', { name: '计算机学院' }).click()
  await expect(table.first()).toContainText('程序设计大赛')
  for (const select of await page.locator('.detail-filter-bar .el-select').all()) {
    await select.hover()
    await select.locator('.el-select__clear').click()
  }
  await expect(table).toHaveCount(3)
})

test('明细翻页独立于获奖排名', async ({ page }) => {
  const requests = await setup(page, { many: true })
  const rows = page.locator('.el-table__body tr')
  await expect(rows).toHaveCount(10)
  await expect(page.getByRole('img', { name: /当前筛选中有 12 项赛事获奖/ })).toBeVisible()
  await page.locator('.detail-pagination .btn-next').click()
  await expect(rows).toHaveCount(2)
  await expect(rows.first()).toContainText('统计赛事 11')
  expect(requests.filter(url => url.searchParams.get('ranking') === 'true')).toHaveLength(1)
  expect(requests.find(url => url.pathname === '/api/statistics/dashboard').searchParams.get('include_competition_stats')).toBe('false')
})

// ==================== 导出上报三分支 ====================

for (const year of ['2025', '']) {
  test(`看板进入名单和导出沿用获奖年份 ${year || '全部'}，可切回原始名单`, async ({ page }) => {
    const requests = await setup(page)
    const input = page.getByPlaceholder('全部获奖年份')
    await expect(page.getByRole('button', { name: '获奖明细' }).first()).toBeVisible()
    if (year) {
      await input.fill(year)
      await input.press('Enter')
      await input.blur()
    } else {
      await input.hover()
      await page.locator('.el-date-editor .clear-icon').click()
    }
    await expect(page.getByText('获奖年份 ' + (year || '全部'), { exact: true })).toBeVisible()
    await expect.poll(() => requests.filter(u => u.pathname === '/api/statistics/dashboard/competitions').at(-1).searchParams.get('year') || '').toBe(year)
    await page.getByRole('button', { name: '获奖明细' }).first().click()
    const listCalls = () => requests.filter(u => u.pathname === '/api/award/comp-awards')
    await expect.poll(() => listCalls().at(-1)?.searchParams.get('award_year')).toBe(year)
    await expect(page.getByText(/统计去重/)).toBeVisible()
    await page.getByRole('button', { name: '导出 Excel' }).click()
    await expect.poll(() => listCalls().find(u => !u.searchParams.has('page'))?.searchParams.get('award_year')).toBe(year)
    await page.getByRole('button', { name: '查看原始名单' }).click()
    await expect.poll(() => listCalls().at(-1)?.searchParams.has('award_year')).toBe(false)
  })
}

test('导出上报：成功下载与成功提示', async ({ page }) => {
  const requests = await setup(page)
  await page.getByPlaceholder('按赛事名称筛选').fill('程序设计')
  await page.getByText('按级别筛选', { exact: true }).click()
  await page.getByRole('option', { name: '国家级' }).click()
  await page.locator('.el-select').filter({ hasText: '按所属单位筛选' }).click()
  await page.getByRole('option', { name: '计算机学院' }).click()
  await expect(page.locator('.award-totals')).toContainText('省部级 3 项 · 5 人次')
  const year = page.getByPlaceholder('全部获奖年份')
  const previousYear = String(new Date().getFullYear() - 1)
  await year.fill(previousYear)
  await year.press('Enter')
  await year.blur()
  for (const endpoint of ['/api/statistics/dashboard', '/api/statistics/dashboard/competitions']) {
    await expect.poll(() => requests.filter(q => q.pathname === endpoint).at(-1)?.searchParams.get('year')).toBe(previousYear)
  }
  const downloadEvent = page.waitForEvent('download')
  await page.getByRole('button', { name: /导出上报Excel/ }).click()
  const download = await downloadEvent
  const report = requests.find(url => url.pathname === '/api/award/export/report')
  expect(Object.fromEntries(report.searchParams)).toEqual({
    year: previousYear, name: '程序设计', level: '国家级', college: '计算机学院'
  })
  expect(download.suggestedFilename()).toBe(`${previousYear}年学科竞赛获奖上报汇总.xlsx`)
  await expect(page.locator('.el-message').filter({ hasText: '导出成功' })).toBeVisible()
})

test('导出上报：JSON 错误与网络失败提示', async ({ page }) => {
  await setup(page, { exportJsonError: true })
  await page.getByRole('button', { name: /导出上报Excel/ }).click()
  await expect(page.locator('.el-message').filter({ hasText: '导出服务不可用' })).toBeVisible()

  await setup(page, { exportNetworkFail: true })
  await page.getByRole('button', { name: /导出上报Excel/ }).click()
  await expect(page.locator('.el-message').filter({ hasText: '网络请求失败' })).toBeVisible()
})
