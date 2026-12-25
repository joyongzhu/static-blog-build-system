<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, computed } from 'vue'
import { EditorView, basicSetup } from 'codemirror'
import { markdown } from '@codemirror/lang-markdown'
import MarkdownIt from 'markdown-it'
import { ArrowLeft, Eye, Save, CodeXml, Columns2 } from '@lucide/vue'
const props = defineProps<{ name: string; text: string; dirty: boolean }>()
const emit = defineEmits<{ save: []; close: []; preview: []; change: [text: string] }>()
const target = ref<HTMLElement>()
const split = ref(true)
let editor: EditorView
const md = new MarkdownIt({ html: false, linkify: false })
md.renderer.rules.image = (tokens, i) => '［图片 · ' + md.utils.escapeHtml(tokens[i].content) + '］'
const html = computed(() => md.render(props.text.replace(/^---\r?\n[\s\S]*?\r?\n---[ \t]*\r?\n/, '')))
function shortcut(e: KeyboardEvent) {
  if (e.ctrlKey && e.key.toLowerCase() === 's') {
    e.preventDefault()
    emit('save')
  }
}
onMounted(() => {
  editor = new EditorView({
    parent: target.value,
    doc: props.text,
    extensions: [
      basicSetup,
      markdown(),
      EditorView.lineWrapping,
      EditorView.updateListener.of((u) => {
        if (u.docChanged) emit('change', u.state.doc.toString())
      }),
    ],
  })
  window.addEventListener('keydown', shortcut)
  requestAnimationFrame(() => editor.focus())
})
onBeforeUnmount(() => {
  editor.destroy()
  window.removeEventListener('keydown', shortcut)
})
</script>
<template>
  <header>
    <button class="quiet" @click="emit('close')"><ArrowLeft />文章管理</button>
    <b class="ellipsis">{{ name }}</b
    ><small>{{ dirty ? '未保存' : '已保存' }}</small> <span class="grow" /><button
      :class="{ active: split }"
      @click="split = !split"
    >
      <Columns2 />分屏
    </button>
    <button @click="emit('preview')"><Eye />网站预览</button>
    <button class="primary" :disabled="!dirty" title="Ctrl+S" @click="emit('save')">
      <Save />保存原文
    </button>
  </header>
  <div class="panes">
    <section>
      <h3><CodeXml /> Markdown</h3>
      <div class="code" ref="target" />
    </section>
    <section v-if="split">
      <h3><Eye />实时预览 <small>图片及最终样式请查看网站预览</small></h3>
      <article class="prose" @click.prevent v-html="html"></article>
    </section>
  </div>
</template>
