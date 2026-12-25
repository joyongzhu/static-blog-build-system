<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import {
  Files,
  Images,
  Download,
  Plus,
  Trash2,
  Palette,
  CloudUpload,
  FolderOpen,
  Folder,
  Search,
  RefreshCw,
  Check,
  FileText,
  MoreHorizontal,
  ExternalLink,
  PencilLine,
  FolderSearch,
  Eye,
  Box,
  ArrowUpRight,
  CheckCircle2,
  AlertCircle,
  X,
  LoaderCircle,
  Square,
  ChevronRight,
  HardDrive,
  BookOpen,
  Sun,
  Moon,
  ShieldCheck,
  Info,
  FolderPlus,
} from '@lucide/vue'
import Landscape from './Landscape.vue'
import Editor from './Editor.vue'
import {
  api,
  type Theme,
  type Record,
  type Report,
  type Project,
  type Workspace,
  type Note,
  type Document,
} from './api'
const nav = [
  { name: '文章管理', icon: Files },
  { name: '网站外观', icon: Palette },
  { name: '发布设置', icon: CloudUpload },
  { name: '资源管理', icon: Images },
]
const page = ref(0)
const p = ref<Project>({ Source: '', Selected: [], Theme: '松间', Title: '我的博客', Repository: '' })
const notes = ref<Note[]>([])
const filter = ref(0),
  query = ref(''),
  menu = ref(''),
  busy = ref(''),
  preview = ref('')
const toast = ref(''),
  problem = ref(false)
const selected = computed(() => new Set(p.value.Selected))
const included = (n: Note) => selected.value.has(n.Path)
const tabs = computed(() => [
  { label: '全部文章', list: notes.value },
  { label: '已选择', list: notes.value.filter(included) },
  { label: '草稿', list: notes.value.filter((n) => n.Draft) },
])
const visible = computed(() =>
  tabs.value[filter.value].list.filter((n) =>
    (n.Title + n.Path).toLowerCase().includes(query.value.trim().toLowerCase()),
  ),
)
const selectable = computed(() => visible.value.filter((n) => !n.Draft && !n.Issue))
const all = computed(() => selectable.value.length > 0 && selectable.value.every(included))
const doc = ref<Document>(),
  filename = ref(''),
  content = ref('')
const dirty = computed(
  () => !!doc.value && doc.value.Text.replace(/\r\n/g, '\n') !== content.value.replace(/\r\n/g, '\n'),
)
const target = computed(() => {
  const [user, repo] = p.value.Repository.split('/')
  if (!user || !repo) return ''
  const domain = user.toLowerCase() + '.github.io'
  return 'https://' + domain + '/' + (repo.toLowerCase() === domain ? '' : repo + '/')
})
let timer: number
function notify(message: string, error = false) {
  window.clearTimeout(timer)
  toast.value = message
  problem.value = error
  if (!error) timer = window.setTimeout(() => (toast.value = ''), 4500)
}
async function task(label: string, action: () => Promise<void>) {
  if (busy.value) return
  busy.value = label
  toast.value = ''
  menu.value = ''
  try {
    await action()
  } catch (err) {
    notify(String(err), true)
  } finally {
    busy.value = ''
  }
}
function adopt(w: Workspace) {
  if (!w.Project.Source) return
  p.value = w.Project
  notes.value = w.Notes
}
function refresh() {
  return task('扫描中', async () => {
    adopt(await api().Load())
    if (p.value.Source) notify('已同步目录，共 ' + notes.value.length + ' 篇文章')
  })
}
onMounted(() =>
  task('读取项目', async () => {
    adopt(await api().Load())
    installed.value = (await api().Themes()) || []
  }),
)
function choose() {
  if (p.value.Source && !confirm('选择其他目录将重置勾选和发布仓库，原文件不受影响。继续吗？')) return
  task('选择目录', async () => {
    const w = await api().Choose()
    if (!w.Project.Source) return
    adopt(w)
    filter.value = 0
    query.value = ''
    page.value = 0
    preview.value = ''
    notify('已载入目录，请勾选允许公开的文章')
  })
}
function change(items: Note[], include: boolean) {
  task('保存选择', async () => {
    const set = new Set(p.value.Selected)
    for (const n of items) {
      if (include) set.add(n.Path)
      else set.delete(n.Path)
    }
    const updated = { ...p.value, Selected: [...set] }
    await api().Save(updated)
    p.value = updated
  })
}
function save() {
  task('保存设置', async () => {
    p.value.Title = p.value.Title.trim()
    p.value.Repository = p.value.Repository.trim()
    await api().Save(p.value)
    notify('已保存网站设置')
  })
}
function run(action: string) {
  if (action === 'publish' && !p.value.Repository) {
    page.value = 2
    notify('请先填写 GitHub 仓库')
    return
  }
  if (!p.value.Selected.length && action !== 'draft') {
    page.value = 0
    notify('请勾选要构建的文章')
    return
  }
  task(action === 'publish' ? '准备发布' : 'Hugo 正在构建', async () => {
    const result = await api().Run(p.value, action, filename.value, content.value)
    preview.value = result.URL || ''
    if (action === 'publish') history.value = (await api().History()) || []
    notify(result.Message)
  })
}
function stop() {
  task('停止预览', async () => {
    await api().Stop()
    preview.value = ''
    notify('已停止本地预览')
  })
}
function open(mode: 'output' | 'external' | 'locate', file = '') {
  task('打开文件', () => api().Open(file, mode))
}
function edit(n: Note) {
  task('打开原文', async () => {
    const d = await api().Read(n.Path)
    filename.value = n.Path
    content.value = d.Text
    doc.value = d
  })
}
function onWrite(text: string) {
  const wasDirty = dirty.value
  content.value = text
  if (wasDirty !== dirty.value) void api().Dirty(dirty.value)
}
function write() {
  if (!dirty.value) return
  task('保存原文', async () => {
    const d = await api().Edit(filename.value, { Revision: doc.value!.Revision, Text: content.value })
    doc.value = d
    await api().Dirty(dirty.value)
    notify('已保存原文')
  })
}
async function leave(next: number) {
  if (doc.value) {
    if (dirty.value && !confirm('放弃未保存的修改？')) return
    doc.value = undefined
    content.value = ''
    filename.value = ''
    await api().Dirty(false)
    await refresh()
  }
  page.value = next
}
function folder(path: string) {
  return path.split('/').slice(0, -1).join('/') || '根目录'
}
const installed = ref<Theme[]>([])
const history = ref<Record[]>([])
const themeLink = ref('')
const report = ref<Report>()
const assetQuery = ref('')
const assetFilter = ref('全部')
function install() {
  if (!themeLink.value.trim()) return
  if (!confirm('主题可能包含第三方脚本并影响网站内容。只安装可信仓库的主题。继续下载吗？')) return
  task('下载并检查主题', async () => {
    const item = await api().Install(themeLink.value.trim())
    installed.value = await api().Themes()
    themeLink.value = ''
    notify(item.Name + ' 已安装，请先试用再应用')
  })
}
function trial(theme: Theme) {
  task('正在试构建主题', async () => {
    preview.value = await api().Trial({ ...p.value, Theme: theme.ID })
    notify('已在浏览器打开试用站点，当前主题未改变')
  })
}
function applyTheme(theme: Theme) {
  task('验证主题兼容性', async () => {
    const next = { ...p.value, Theme: theme.ID }
    await api().Save(next)
    p.value = next
    notify('已应用 ' + theme.Name)
  })
}
function scanAssets() {
  task('检查选中文章的资源', async () => {
    report.value = undefined
    report.value = await api().Resources(p.value)
  })
}
watch(page, async (n) => {
  if (n === 3) scanAssets()
  if (n === 2) history.value = (await api().History()) || []
})
function authDir(remove = '') {
  task('更新资源授权', async () => {
    p.value.ResourceDirs = (await api().Directory(remove)) || []
    report.value = await api().Resources(p.value)
  })
}
function optimize() {
  task('更新图片设置', async () => {
    const next = { ...p.value, Optimize: !p.value.Optimize }
    await api().Save(next)
    p.value = next
    report.value = undefined
    report.value = await api().Resources(p.value)
  })
}
const assets = computed(() =>
  (report.value?.Items || []).filter(
    (a) =>
      (a.Article + a.Reference + a.File).toLowerCase().includes(assetQuery.value.toLowerCase()) &&
      (assetFilter.value === '全部' ||
        (assetFilter.value === '异常' && a.Issue) ||
        (assetFilter.value === '重复' && a.Duplicate) ||
        (assetFilter.value === '外链' && a.Remote)),
  ),
)
function size(bytes: number) {
  return bytes >= 1048576 ? (bytes / 1048576).toFixed(1) + ' MB' : Math.ceil(bytes / 1024) + ' KB'
}
const themes = ['松间', '夜航'] as const
</script>
<template>
  <div class="shell" @click="menu = ''" @keydown.esc="menu = ''">
    <aside>
      <div class="brand">
        <svg viewBox="0 0 40 40" width="38" height="38" aria-hidden="true">
          <rect width="40" height="40" rx="12" fill="#166957" />
          <path d="M6 28L18 8l5 8-7 12Z" fill="#fff" />
          <path d="M18 28l9-15 8 15Z" fill="#bce2b8" />
          <path d="M12 31h18" stroke="#fff" stroke-width="1.5" /></svg
        >SBBS
      </div>
      <div class="group">工作空间</div>
      <nav>
        <button
          v-for="(entry, i) in nav"
          :key="i"
          :class="{ active: i === page }"
          @click="leave(i)"
          :disabled="!p.Source && i !== 0"
        >
          <component :is="entry.icon" />{{ entry.name }}
        </button>
      </nav>
      <template v-if="p.Source && !doc">
        <div class="group">项目工具</div>
        <nav>
          <button @click="choose"><FolderOpen />切换笔记目录</button>
          <button @click="open('output')"><HardDrive />打开构建目录</button>
          <button v-if="preview" @click="stop"><Square />停止预览</button>
        </nav>
      </template>
      <div class="grow" />
      <div v-if="preview" class="online">
        <i />本地预览中<button class="icon" title="停止预览" @click="stop"><Square /></button>
      </div>
      <div class="engine">
        <span class="hex">H</span>
        <div>Hugo Extended<small>v0.173.1</small></div>
      </div>
      <div class="version"><span>SBBS</span> v0.3.0</div>
    </aside>
    <main :inert="!!busy">
      <Editor
        v-if="doc"
        :name="filename"
        :text="content"
        :dirty="dirty"
        @change="onWrite"
        @close="leave(0)"
        @save="write"
        @preview="run('draft')"
      />
      <template v-else>
        <header>
          <h1>{{ nav[page].name }}</h1>
          <span class="grow" />
          <template v-if="p.Source">
            <button @click="run('build')"><Box />构建网站</button>
            <button @click="run('preview')"><Eye />本地预览</button>
            <button class="primary" @click="run('publish')"><CloudUpload />发布网站</button>
          </template>
        </header>
        <div v-if="!p.Source" class="welcome">
          <div class="intro">
            <Landscape tall />
            <div>
              <h2>把笔记变成博客</h2>
              <p>选择一个 Markdown 目录，开始管理你的静态网站。</p>
              <button class="primary" @click="choose"><FolderPlus />选择笔记目录</button>
            </div>
          </div>
          <div class="steps">
            <div>
              <BookOpen />
              <h3>选择文章</h3>
              默认不勾选任何文件。只有选中的文章和引用的附件会进入网站。
            </div>
            <div>
              <Palette />
              <h3>查看效果</h3>
              使用两套内置主题和 Hugo 在本地预览。无需登录 GitHub。
            </div>
            <div>
              <ShieldCheck />
              <h3>确认后发布</h3>
              检查清单并确认推送。构建过程不会修改 Markdown 原文。
            </div>
          </div>
        </div>
        <div v-else-if="page === 0" class="workspace">
          <section class="hero">
            <Landscape />
            <div class="identity">
              <div class="site-title">
                <h2 class="ellipsis" :title="p.Title">{{ p.Title }}</h2>
                <button class="icon" title="编辑网站信息" @click="page = 1"><PencilLine /></button>
              </div>
              <div class="path">
                <FolderOpen /><span class="ellipsis" :title="p.Source">{{ p.Source }}</span>
              </div>
              <div class="tags">
                <button @click="page = 1">
                  <Palette />{{
                    installed.find((t) => t.ID === p.Theme)?.Name || p.Theme
                  }}主题<ChevronRight />
                </button>
                <button @click="page = 2">
                  <CloudUpload />{{ p.Repository || '设置发布仓库' }}<ChevronRight />
                </button>
              </div>
            </div>
          </section>
          <div class="toolbar">
            <div class="tabs">
              <button
                v-for="(t, i) in tabs"
                :key="i"
                :class="{ current: filter === i }"
                @click="filter = i"
              >
                {{ t.label }}<span>{{ t.list.length }}</span>
              </button>
            </div>
            <span class="grow" />
            <label class="search"
              ><Search /><input
                v-model="query"
                placeholder="搜索文章或路径"
                aria-label="搜索文章或路径" /><button v-if="query" class="icon" @click="query = ''">
                <X /></button
            ></label>
            <button class="icon refresh" title="重新扫描" aria-label="重新扫描" @click="refresh">
              <RefreshCw />
            </button>
          </div>
          <div class="list" @scroll="menu = ''">
            <table>
              <colgroup>
                <col style="width: 54px" />
                <col />
                <col style="width: 19%" />
                <col style="width: 19%" />
                <col style="width: 12%" />
                <col style="width: 62px" />
              </colgroup>
              <thead>
                <tr>
                  <th>
                    <input
                      type="checkbox"
                      aria-label="勾选当前筛选范围"
                      :checked="all"
                      :indeterminate="!all && selectable.some(included)"
                      :disabled="!selectable.length"
                      @change="change(selectable, !all)"
                    />
                  </th>
                  <th>文章标题</th>
                  <th>所在目录</th>
                  <th>修改时间</th>
                  <th>状态</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(n, i) in visible" :key="n.Path">
                  <td>
                    <input
                      type="checkbox"
                      :aria-label="'选择 ' + n.Title"
                      :checked="included(n)"
                      :disabled="n.Draft || !!n.Issue"
                      @change="change([n], !included(n))"
                    />
                  </td>
                  <td>
                    <button class="article" @click="edit(n)" :title="n.Path">
                      <FileText /><span class="ellipsis">{{ n.Title }}</span>
                    </button>
                  </td>
                  <td>
                    <div class="folder">
                      <Folder /><span class="ellipsis" :title="n.Path">{{ folder(n.Path) }}</span>
                    </div>
                  </td>
                  <td class="time">{{ n.Modified }}</td>
                  <td>
                    <span
                      class="pill"
                      :class="n.Issue ? 'bad' : n.Draft ? 'draft' : included(n) ? 'chosen' : ''"
                      :title="n.Issue"
                      ><i />{{
                        n.Issue ? '异常' : n.Draft ? '草稿' : included(n) ? '已选择' : '未选择'
                      }}</span
                    >
                  </td>
                  <td style="position: relative">
                    <button
                      class="icon"
                      :aria-label="n.Title + '操作'"
                      @click.stop="menu = menu === n.Path ? '' : n.Path"
                    >
                      <MoreHorizontal />
                    </button>
                    <div v-if="menu === n.Path" class="popover" :class="{ up: i >= 3 }">
                      <button @click="edit(n)"><PencilLine />编辑原文</button>
                      <button @click="open('external', n.Path)"><ExternalLink />默认应用打开</button>
                      <button @click="open('locate', n.Path)"><FolderSearch />定位文件</button>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
            <div v-if="visible.length === 0" class="empty">
              <Files />{{ notes.length ? '没有匹配的文章' : '此目录中没有 Markdown 文件' }}
            </div>
          </div>
          <footer>
            <span
              >已选择 <b>{{ selected.size }}</b> / {{ notes.length }} 篇</span
            ><span class="grow" /><ShieldCheck /> 仅构建已选择的文章及其引用的附件
          </footer>
        </div>
        <div v-else class="settings">
          <section v-if="page === 3" class="resources">
            <div class="row">
              <h2>引用检查</h2>
              <span class="grow" /><button @click="scanAssets"><RefreshCw />重新检查</button>
            </div>
            <p>检查已选择的 {{ selected.size }} 篇文章。相同内容自动去重，外链保留原地址。</p>
            <div class="metrics" v-if="report">
              <div>
                本地资源<b>{{ report.Unique }}</b>
              </div>
              <div>
                去重后大小<b>{{ size(report.Bytes) }}</b>
              </div>
              <div>
                重复引用<b>{{ report.Duplicates }}</b>
              </div>
              <div>
                异常引用<b :class="{ warn: report.Problems }">{{ report.Problems }}</b>
              </div>
            </div>
            <div class="row">
              <strong>额外资源目录</strong><span class="grow" /><button @click="authDir()">
                <Plus />授权文件夹
              </button>
            </div>
            <p>默认仅允许笔记目录。授权后，选中文章引用的图片和 PDF 可随网站公开。</p>
            <div class="row review" v-for="dir in p.ResourceDirs" :key="dir">
              <Folder />{{ dir }}<span class="grow" /><button @click="authDir(dir)">
                <Trash2 />移除
              </button>
            </div>
            <div class="row optimize">
              <input
                aria-label="优化图片"
                type="checkbox"
                :checked="!!p.Optimize"
                @change="optimize"
              />优化 JPEG / PNG 并移除元数据 <small>只处理构建副本，可能影响方向、动图和画质</small>
            </div>
            <div class="row filters">
              <button
                v-for="f in ['全部', '异常', '重复', '外链']"
                :key="f"
                :class="{ active: f === assetFilter }"
                @click="assetFilter = f"
              >
                {{ f }}</button
              ><span class="grow" /><input v-model="assetQuery" placeholder="搜索资源或文章" />
            </div>
            <div class="review asset" v-for="(a, i) in assets" :key="i">
              <Images />
              <div class="grow">
                <b>{{ a.Reference }}</b
                ><small>{{ a.Article }} {{ a.File ? ' · ' + a.File : '' }}</small>
                <p class="warn" v-if="a.Issue">{{ a.Issue }}</p>
              </div>
              <span :class="['pill', a.Issue ? 'bad' : a.Duplicate ? 'draft' : 'chosen']">{{
                a.Issue ? '异常' : a.Remote ? '外链' : a.Duplicate ? '重复' : size(a.Bytes)
              }}</span>
              <button @click="open('locate', a.Article)">定位文章</button>
            </div>
            <p v-if="!assets.length">没有匹配的资源引用。</p>
          </section>
          <form v-else-if="page === 1" @submit.prevent="save">
            <h2>网站信息</h2>
            <label>网站标题<input v-model="p.Title" required maxlength="100" /></label>
            <h2>选择主题</h2>
            <p>主题用于本地预览和正式构建。更换主题不会修改笔记。</p>
            <div class="themes">
              <button
                v-for="(theme, i) in themes"
                :key="theme"
                type="button"
                :aria-pressed="p.Theme === theme"
                @click="p.Theme = theme"
              >
                <span class="mini" :class="{ night: i }">
                  <span><Moon v-if="i" /><Sun v-else />全部文章</span
                  ><b class="ellipsis">{{ p.Title }}</b>
                  <span
                    v-for="n in notes.length ? notes.slice(0, 2) : [{ Title: '我的第一篇文章' }]"
                    :key="n.Title"
                    >{{ n.Title }}<ArrowUpRight
                  /></span>
                </span>
                <strong
                  >{{ theme }} <small>{{ i ? '深色卡片' : '浅色手记' }}</small
                  ><span class="grow" /><CheckCircle2 v-if="theme === p.Theme"
                /></strong>
              </button>
            </div>
            <button class="primary"><Check />保存设置</button>
            <h2>添加 Hugo 主题</h2>
            <p>粘贴公开 GitHub 仓库链接，支持 /tree/版本号。仅安装可信主题，需先勾选文章才能试用。</p>
            <div class="row linkbar">
              <input
                class="grow"
                aria-label="主题链接"
                v-model="themeLink"
                placeholder="https://github.com/adityatelange/hugo-PaperMod"
                @keydown.enter.prevent="install"
              /><button type="button" :disabled="!themeLink.trim()" @click="install">
                <Download />下载主题
              </button>
            </div>
            <div v-for="t in installed" :key="t.ID" class="review">
              <Palette /><b>{{ t.Name }}</b
              ><small>{{ t.Revision?.slice(0, 8) }}</small
              ><span class="grow" /><button type="button" @click="trial(t)"><Eye />试用</button
              ><button type="button" :disabled="p.Theme === t.ID" @click="applyTheme(t)">
                {{ p.Theme === t.ID ? '使用中' : '应用主题' }}
              </button>
            </div>
          </form>
          <form v-else @submit.prevent="save">
            <h2>GitHub Pages</h2>
            <p>使用 Git for Windows 推送到专用仓库。首次发布请使用没有 gh-pages 分支的仓库。</p>
            <label
              >目标仓库<input v-model.trim="p.Repository" placeholder="用户名/仓库名" spellcheck="false"
            /></label>
            <div class="target">
              <span>网站地址</span>{{ target || '填写仓库后生成' }}<span>发布分支</span>gh-pages / (root)
            </div>
            <h2>版本保留策略</h2>
            <div class="row modes">
              <button type="button" :class="{ active: p.LatestOnly }" @click="p.LatestOnly = true">
                <Check v-if="p.LatestOnly" />仅保留最新版本
              </button>
              <button type="button" :class="{ active: !p.LatestOnly }" @click="p.LatestOnly = false">
                <Check v-if="!p.LatestOnly" />保留完整历史
              </button>
            </div>
            <p v-if="p.LatestOnly" class="warn">
              下次推送将重写
              gh-pages，分支只保留一个提交。旧版本无法从该分支回退，服务器空间释放可能延迟。
            </p>
            <p v-else>每次内容变化都会追加一个提交，可从 Git 查看历史版本。</p>
            <button class="primary" style="margin-top: 16px"><Check />保存设置</button>
            <details class="log">
              <summary>本地发布记录 · 最近 100 次</summary>
              <p v-if="!history.length">尚无记录</p>
              <div class="review" v-for="(r, i) in history" :key="i">
                {{ r.Time }} · {{ r.Repository }} · {{ r.Articles }} 篇 · {{ r.Files }} 个文件 ·
                {{ r.LatestOnly ? '单版本' : '完整历史' }} · {{ r.Result }} {{ r.Commit.slice(0, 8) }}
              </div>
            </details>
            <h2>本次发布范围 · {{ selected.size }} 篇</h2>
            <div class="info">
              <Info />只会上传静态网站和引用的附件。未勾选的旧页面将下线。首次推送后，请在仓库 Settings →
              Pages 中选择上面的发布分支和目录。
            </div>
            <div class="review" v-for="f in p.Selected" :key="f"><FileText />{{ f }}</div>
          </form>
        </div>
      </template>
    </main>
    <div v-if="busy || toast" role="status" class="toast" :class="{ problem: problem && !busy }">
      <LoaderCircle v-if="busy" class="spin" /><AlertCircle v-else-if="problem" /><CheckCircle2 v-else />
      <span>{{ busy || toast }}</span
      ><button class="icon" v-if="!busy" @click="toast = ''"><X /></button>
    </div>
    <div v-if="busy" class="mask"></div>
  </div>
</template>
