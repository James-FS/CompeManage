import { test, expect } from 'playwright-test-coverage'

async function setup(page, fail = false) {
  await page.addInitScript(() => {
    localStorage.setItem('token', 'manager-ui-test')
    localStorage.setItem('role', 'competition_manager')
    localStorage.setItem('userInfo', JSON.stringify({ id: 1, name: '赛事负责人' }))
  })
  const record = { id: 7, student_name: '学生甲', comp_name: '数学建模', project_name: '申报项目', status: 0, award_level: '省级一等奖', award_name: '一等奖', update_time: '2026-10-19T09:00:00+08:00' }
  await page.route(url => url.pathname.startsWith('/api/'), async route => {
    const path = new URL(route.request().url()).pathname
    if (route.request().method() === 'PUT' && fail) {
      await route.fulfill({ status: 403, json: { msg: '赛事不存在或不在可访问范围' } })
      return
    }
    let data = []
    if (path === '/api/award/audit/list') data = { list: [record], total: 1 }
    if (path === '/api/award/audit/detail/7') data = record
    await route.fulfill({ json: { code: 200, message: 'success', data } })
  })
}

test('负责人快捷通过申报后更新审核状态', async ({ page }) => {
  await setup(page)
  await page.goto('/#/award/audit')
  const row = page.getByRole('row').filter({ hasText: '学生甲' })
  await row.getByRole('button', { name: '通过', exact: true }).click()
  const request = page.waitForRequest(request => request.method() === 'PUT' && request.url().endsWith('/7/pass'))
  await page.getByRole('button', { name: '确定通过', exact: true }).click()
  expect((await request).postDataJSON().update_time).toBe('2026-10-19T09:00:00+08:00')
  await expect(row.getByText('已通过', { exact: true })).toBeVisible()
})

test('快捷审核遇到重合成员时可取消，确认后携带本次核对标识', async ({ page }) => {
  await setup(page)
  const bodies = []
  await page.route('**/api/award/audit/7/pass', async route => {
    const body = route.request().postDataJSON()
    bodies.push(body)
    if (body.duplicate_token === 'checked') {
      return route.fulfill({ json: { code: 200 } })
    }
    return route.fulfill({ status: 409, json: {
      code: 409, error_type: 'award_duplicate', message: '发现已通过的相同团队', data: { token: 'checked', records: [
        { id: 7, project_name: '当前', award_time: '2026-07-05', award_level: '省级一等奖', members: [{ student_id: '01', name: '甲' }, { student_id: '02', name: '乙' }] },
        { id: 8, project_name: '已有', award_time: '2026-07-01', award_level: '省级一等奖', members: [{ student_id: '01', name: '甲' }, { student_id: '03', name: '丙' }], proof_urls: ['/api/file/demo.pdf'] },
      ] },
    } })
  })
  await page.goto('/#/award/audit')
  const row = page.getByRole('row').filter({ hasText: '学生甲' })
  for (const action of ['暂不通过', '已核实为不同获奖，继续通过']) {
    await row.getByRole('button', { name: '通过', exact: true }).click()
    await page.getByRole('button', { name: '确定通过', exact: true }).click()
    await expect(page.getByText('发现已通过的相同团队')).toBeVisible()
    await expect(page.getByText(/重合成员.*甲（01）/)).toBeVisible()
    await expect(page.getByText(/仅本次.*乙（02）/)).toBeVisible()
    await expect(page.getByText(/仅原记录.*丙（03）/)).toBeVisible()
    await expect(page.getByRole('button', { name: '查看证明 1' })).toBeVisible()
    await page.getByRole('button', { name: action, exact: true }).click()
    if (action === '暂不通过') {
      await expect(row.getByText('待审核', { exact: true })).toBeVisible()
      expect(bodies).toHaveLength(1)
    }
  }
  await expect(row.getByText('已通过', { exact: true })).toBeVisible()
  expect(bodies).toHaveLength(3)
  expect(bodies[2]).toEqual({ ...bodies[1], duplicate_token: 'checked' })
})

test('审核详情显示每份证明材料并打开所选附件', async ({ page }) => {
  await setup(page)
  const base = '/api/file/download/award_cert/01234567890123456789012345678901_'
  const urls = [`${base}certificate.pdf`, `${base}results.docx`]
  await page.route('**/api/award/audit/detail/7', route => route.fulfill({ json: {
    code: 200, data: { id: 7, status: 0, cert_image: urls[0], proof_urls: urls },
  } }))
  await page.goto('/#/award/audit/detail/7')
  await expect(page.getByRole('button', { name: 'certificate.pdf' })).toBeVisible()
  const requested = page.waitForRequest(request => new URL(request.url()).pathname === urls[1])
  await page.getByRole('button', { name: 'results.docx' }).click()
  await requested
})

test('快捷审核 403 只提示一次，记录仍待审核', async ({ page }) => {
  await setup(page, true)
  await page.goto('/#/award/audit')
  const row = page.getByRole('row').filter({ hasText: '学生甲' })
  await row.getByRole('button', { name: '通过', exact: true }).click()
  await page.getByRole('button', { name: '确定通过', exact: true }).click()
  await expect(page.locator('.el-message')).toHaveCount(1)
  await expect(page.locator('.el-message')).toHaveText('赛事不存在或不在可访问范围')
  await expect(row.getByText('待审核', { exact: true })).toBeVisible()
})

test('详情审核 403 只提示一次，取消确认不会发起审核', async ({ page }) => {
  await setup(page, true)
  let mutations = 0
  page.on('request', request => { if (request.method() === 'PUT') mutations++ })
  await page.goto('/#/award/audit/detail/7')
  await page.getByRole('button', { name: '通过审核', exact: true }).click()
  await page.getByRole('button', { name: '取消', exact: true }).click()
  expect(mutations).toBe(0)
  await expect(page.locator('.el-message')).toHaveCount(0)
  await page.getByRole('button', { name: '通过审核', exact: true }).click()
  await page.getByRole('button', { name: '确定通过', exact: true }).click()
  await expect(page.locator('.el-message')).toHaveCount(1)
  await expect(page.locator('.el-message')).toHaveText('赛事不存在或不在可访问范围')
})

test('单独审核导入证明，提交当前版本', async ({ page }) => {
  await setup(page)
  const version = '2026-12-01T10:00:00+08:00'
  await page.route('**/api/award/audit/list**', route => {
    const proof = new URL(route.request().url()).searchParams.get('source') === 'proof'
    const list = proof ? [{ id: 8, status: 0, project_name: '测试项目', update_time: version, proof_urls: ['/proof.pdf'] }] : []
    return route.fulfill({ json: { code: 200, data: { list, total: list.length } } })
  })
  await page.goto('/#/award/audit')
  await page.getByText('导入获奖证明', { exact: true }).click()
  await page.getByRole('button', { name: '审核证明' }).click()
  await expect(page.getByText('proof.pdf')).toBeVisible()
  const request = page.waitForRequest('**/api/award/audit/8/proofs')
  await page.getByRole('button', { name: '通过并锁定' }).click()
  expect((await request).postDataJSON()).toMatchObject({ status: 'approved', update_time: version })
})
