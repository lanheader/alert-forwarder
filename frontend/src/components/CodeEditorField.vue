<template>
  <div
    ref="container"
    class="code-editor-field"
    :style="{
      '--editor-min-height': minHeight,
      '--editor-max-height': maxHeight
    }"
  />
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { autocompletion, completeFromList } from '@codemirror/autocomplete'
import { EditorState } from '@codemirror/state'
import { EditorView, placeholder as placeholderExtension } from '@codemirror/view'
import { StreamLanguage } from '@codemirror/language'
import { json as jsonLanguage } from '@codemirror/lang-json'
import { yaml as yamlLanguage } from '@codemirror/lang-yaml'
import { nginx as nginxMode } from '@codemirror/legacy-modes/mode/nginx'
import { basicSetup } from 'codemirror'

const props = defineProps({
  modelValue: {
    type: String,
    default: ''
  },
  language: {
    type: String,
    default: 'text'
  },
  placeholder: {
    type: String,
    default: ''
  },
  minHeight: {
    type: String,
    default: '320px'
  },
  maxHeight: {
    type: String,
    default: '720px'
  },
  readonly: {
    type: Boolean,
    default: false
  },
  completions: {
    type: Array,
    default: () => []
  }
})

const emit = defineEmits(['update:modelValue'])

const container = ref(null)
let editorView = null

const editorTheme = EditorView.theme({
  '&': {
    border: '1px solid var(--console-line)',
    borderRadius: '10px',
    backgroundColor: '#fbfdff',
    fontSize: '12px'
  },
  '&.cm-focused': {
    outline: 'none',
    borderColor: 'var(--el-color-primary)',
    boxShadow: '0 0 0 1px color-mix(in srgb, var(--el-color-primary) 32%, transparent)'
  },
  '.cm-scroller': {
    minHeight: 'var(--editor-min-height)',
    maxHeight: 'var(--editor-max-height)',
    overflow: 'auto',
    fontFamily: '"IBM Plex Mono", "SFMono-Regular", Consolas, monospace',
    lineHeight: '1.7'
  },
  '.cm-content': {
    padding: '14px 0',
    caretColor: '#1f2937'
  },
  '.cm-line': {
    padding: '0 14px'
  },
  '.cm-gutters': {
    borderTopLeftRadius: '10px',
    borderBottomLeftRadius: '10px',
    borderRight: '1px solid var(--console-line)',
    backgroundColor: '#f3f7fb',
    color: '#64748b'
  },
  '.cm-activeLine': {
    backgroundColor: 'rgba(37, 99, 235, 0.06)'
  },
  '.cm-activeLineGutter': {
    backgroundColor: 'rgba(37, 99, 235, 0.08)'
  },
  '.cm-placeholder': {
    color: '#94a3b8'
  }
})

const languageExtension = computed(() => {
  switch (props.language) {
    case 'yaml':
      return yamlLanguage()
    case 'json':
      return jsonLanguage()
    case 'nginx':
      return StreamLanguage.define(nginxMode)
    default:
      return []
  }
})

const completionExtension = computed(() => {
  if (!props.completions.length) {
    return []
  }
  const options = props.completions.map((item) => {
    if (typeof item === 'string') {
      return { label: item, type: 'variable' }
    }
    return item
  })
  return autocompletion({
    override: [completeFromList(options)],
    activateOnTyping: true,
    maxRenderedOptions: 100
  })
})

function buildState(doc) {
  return EditorState.create({
    doc: String(doc || ''),
    extensions: [
      basicSetup,
      EditorView.lineWrapping,
      editorTheme,
      props.readonly ? EditorState.readOnly.of(true) : [],
      props.readonly ? EditorView.editable.of(false) : [],
      props.placeholder ? placeholderExtension(props.placeholder) : [],
      languageExtension.value,
      completionExtension.value,
      EditorView.updateListener.of((update) => {
        if (!update.docChanged) {
          return
        }
        const nextValue = update.state.doc.toString()
        if (nextValue !== props.modelValue) {
          emit('update:modelValue', nextValue)
        }
      })
    ]
  })
}

function mountEditor() {
  if (!container.value) {
    return
  }
  editorView?.destroy()
  editorView = new EditorView({
    state: buildState(props.modelValue),
    parent: container.value
  })
}

onMounted(() => {
  mountEditor()
})

onBeforeUnmount(() => {
  editorView?.destroy()
  editorView = null
})

watch(() => props.modelValue, (nextValue) => {
  if (!editorView) {
    return
  }
  const currentValue = editorView.state.doc.toString()
  if (String(nextValue || '') === currentValue) {
    return
  }
  editorView.dispatch({
    changes: {
      from: 0,
      to: currentValue.length,
      insert: String(nextValue || '')
    }
  })
})

watch(() => [props.language, props.readonly, props.placeholder, props.completions], () => {
  mountEditor()
})
</script>

<style scoped>
.code-editor-field {
  width: 100%;
}

.code-editor-field :deep(.cm-tooltip-autocomplete) {
  max-width: min(680px, 86vw);
  border: 1px solid var(--console-line);
  border-radius: 8px;
  box-shadow: 0 14px 36px rgba(15, 23, 42, 0.16);
}

.code-editor-field :deep(.cm-tooltip-autocomplete > ul) {
  max-height: 280px;
  font-family: "IBM Plex Mono", "SFMono-Regular", Consolas, monospace;
}
</style>
