<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  Files,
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
import { api, type Project, type Workspace, type Note, type Document } from './api'
const nav = [
  { name: '文章管理', icon: Files },
  { name: '网站外观', icon: Palette },
  { name: '发布设置', icon: CloudUpload },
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
onMounted(() => task('读取项目', async () => adopt(await api().Load())))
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
    if (result.URL) preview.value = result.URL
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
        <div>Hugo Extended<small>v0.147.9</small></div>
      </div>
      <div class="version"><span>SBBS</span> v0.2.0</div>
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
                <button @click="page = 1"><Palette />{{ p.Theme }}主题<ChevronRight /></button>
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
          <form v-if="page === 1" @submit.prevent="save">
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
            <button class="primary"><Check />保存设置</button>
            <h2>本次发布范围 · {{ selected.size }} 篇</h2>
            <div class="info">
              <Info />只会上传静态网站和引用的附件。未勾选的旧页面将下线，历史提交会保留。首次推送后，请在仓库
              Settings → Pages 中选择上面的发布分支和目录。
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
