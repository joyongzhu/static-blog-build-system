import { chromium } from 'playwright-core'
import { preview } from 'vite'
import { strict as assert } from 'node:assert'
import { mkdir } from 'node:fs/promises'

const server = await preview({ preview: { host: '127.0.0.1', port: 0 } })
const browser = await chromium.launch({ executablePath: process.env.CHROME_PATH || '/usr/bin/chromium' })
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 850 }, locale: 'zh-CN' })
  const errors = []
  page.on('pageerror', (error) => errors.push(error.message))
  await page.addInitScript(() => {
    const rows = [
      ['山野手记：沿着溪流去散步', '生活随笔', '06-18 14:32', 1],
      ['用 Hugo 搭建我的数字花园', '技术笔记', '06-17 21:08', 1],
      ['读《瓦尔登湖》的一些摘录', '读书笔记', '06-15 09:45', 1],
      ['六月的光，和一卷胶片', '摄影记录', '06-12 16:20', 2],
      ['Markdown 写作工作流', '技术笔记', '06-10 11:26', 1],
      ['在大理，等一场日落', '旅行日记', '06-08 18:56', 0],
      ['聊聊我的书桌与日常工具', '生活随笔', '06-05 20:15', 1],
      ['关于这个博客', '关于', '06-01 10:30', 0],
      ['下一次去看海', '旅行日记', '05-29 08:12', 2],
      ['日落时的植物园', '摄影记录', '05-24 11:08', 1],
      ['香樟树下', '生活随笔', '05-21 14:30', 1],
      ['我的阅读清单', '读书笔记', '05-18 12:05', 0],
    ]
    const Notes = rows.map(([Title, folder, date, type]) => ({
      Path: folder + '/' + Title + '.md',
      Title,
      Modified: '2026-' + date,
      Draft: type === 2,
      Issue: '',
    }))
    const workspace = {
      Project: {
        Title: '林间手记',
        LatestOnly: true,
        ResourceDirs: [],
        Theme: '松间',
        Source: 'D:\\Notes\\Forest Journal',
        Repository: 'lin/forest-journal',
        Selected: Notes.filter((_, i) => rows[i][3] === 1).map((n) => n.Path),
      },
      Notes,
    }
    let ready = false
    let themes = []
    let Text =
      '# 山野手记：沿着溪流去散步\n\n六月的清晨，我沿着溪流往山里走。雨刚停，树梢还在滴水，石头上长满了青苔。\n\n> 走得慢一点，才听得见水流的声音。\n\n## 林间的小径\n\n出发前只带了三样东西：\n\n- 一本空白的口袋笔记本\n- 一台装好胶卷的相机\n- 一壶温热的乌龙茶\n\n过了木桥，路分成两条。我选了靠近 **杉树林** 的那一条。山风吹过，光在树影里晃动。\n\n## 回程\n\n日落前，沿着原路慢慢走回去。'
    window.go = {
      main: {
        App: {
          Themes: async () => themes,
          History: async () => [],
          Install: async (link) => {
            let item = {
              ID: 'paper',
              Name: 'adityatelange/hugo-PaperMod',
              URL: link,
              Revision: '2ede2cdb',
            }
            themes = [item]
            return item
          },
          Trial: async () => 'http://127.0.0.1:12345/',
          Directory: async (remove) => (remove ? [] : ['D:/Pictures']),
          Resources: async () => ({
            Unique: 2,
            Duplicates: 1,
            Problems: 1,
            Bytes: 1720192,
            Items: [
              { Article: Notes[0].Path, Reference: './images/river.jpg', Bytes: 1342016 },
              { Article: Notes[1].Path, Reference: '![[forest.png]]', Bytes: 378176 },
              {
                Article: Notes[2].Path,
                Reference: './images/forest.png',
                Bytes: 378176,
                Duplicate: true,
              },
              {
                Article: Notes[4].Path,
                Reference: './assets/editor.png',
                Issue: '文件不存在，请检查引用路径',
              },
              { Article: Notes[5].Path, Reference: 'https://example.com/logo.png', Remote: true },
            ],
          }),
          Load: async () => (ready ? workspace : { Project: { Source: '' } }),
          Choose: async () => {
            ready = true
            return workspace
          },
          Read: async () => ({ Text, Revision: '1' }),
          Dirty: async () => {},
          Edit: async (_, d) => {
            Text = d.Text
            return d
          },
          Save: async (p) => {
            workspace.Project = p
          },
          Run: async () => ({ Message: '构建成功', URL: '' }),
        },
      },
    }
  })
  await page.goto(server.resolvedUrls.local[0])
  page.setDefaultTimeout(6000)
  const click = (name) => page.getByRole('button', { name, exact: true }).click()
  const shot = async (name) => {
    await page.waitForTimeout(240)
    assert.equal(await page.locator('main').evaluate((el) => el.scrollWidth > el.clientWidth), false)
    if (process.env.UPDATE_SCREENS) {
      await mkdir('../docs/ui', { recursive: true })
      await page.screenshot({ path: '../docs/ui/' + name + '.png', animations: 'disabled' })
    }
  }
  await page.getByText('选择笔记目录', { exact: true }).waitFor()
  await shot('welcome')
  await click('选择笔记目录')
  await page.getByRole('status').getByRole('button').click()
  await shot('library')
  await click('山野手记：沿着溪流去散步')
  await page.locator('.prose h1').waitFor()
  await shot('editor')
  await page.locator('.cm-content').click()
  await page.keyboard.press('Control+End')
  await page.keyboard.insertText(' 归家。')
  await page.getByText('未保存', { exact: true }).waitFor()
  await page.keyboard.press('Control+s')
  await page.getByText('已保存', { exact: true }).waitFor()
  await page.locator('header button').first().click()
  await page.locator('nav button').nth(1).click()
  await page.locator('form').waitFor()
  if (await page.getByRole('status').isVisible())
    await page.getByRole('status').getByRole('button').click()
  await shot('themes')
  page.on('dialog', (dialog) => dialog.accept())
  await page.getByLabel('主题链接').fill('https://github.com/adityatelange/hugo-PaperMod')
  await click('下载主题')
  await click('试用')
  await page.getByText('已在浏览器打开试用站点，当前主题未改变').waitFor()
  await click('应用主题')
  await page.getByText('使用中', { exact: true }).waitFor()
  await page.getByRole('status').getByRole('button').click()
  await page.locator('.settings').evaluate((el) => (el.scrollTop = el.scrollHeight))
  await shot('install')
  await page.locator('.themes button').last().click()
  await click('保存设置')
  await page.locator('nav button').nth(2).click()
  if (await page.getByRole('status').isVisible())
    await page.getByRole('status').getByRole('button').click()
  await page.locator('.settings').evaluate((el) => (el.scrollTop = 0))
  await shot('publish')
  await click('保留完整历史')
  await page.getByText('每次内容变化', { exact: false }).waitFor()
  await click('仅保留最新版本')
  await click('资源管理')
  await page.getByText('文件不存在，请检查引用路径').waitFor()
  await shot('resources')
  await click('异常')
  assert.equal(await page.locator('.asset').count(), 1)
  await click('授权文件夹')
  await click('移除')
  await page.locator('nav button').first().click()
  await page.setViewportSize({ width: 980, height: 680 })
  await page.getByText('夜航主题').waitFor()
  await page.locator('.search input').fill('技术笔记')
  assert.equal(await page.locator('tbody tr').count(), 2)
  await page.getByLabel('勾选当前筛选范围').click()
  await page.getByText('已选择 5 / 12 篇').waitFor()
  await page.locator('.search input').fill('')
  await page.locator('.tabs button').last().click()
  assert.equal(await page.locator('tbody input:disabled').count(), 2)
  assert.deepEqual(errors, [])
  console.log('UI smoke passed')
} finally {
  await browser.close()
  await server.close()
}
