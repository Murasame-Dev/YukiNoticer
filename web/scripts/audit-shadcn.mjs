import fs from 'node:fs'
import path from 'node:path'

const ROOT = process.cwd()

const UI_RULE_TARGETS = [
  'src/pages',
  'src/components/layout',
  'src/components/common',
  'src/config.ts',
  'src/context',
  'src/App.tsx',
]

const BRAND_CHECK_EXTRAS = [
  'src/index.css',
  'src/data',
  'src/lib',
  'src/types',
  'src/components/theme-toggle.tsx',
  'index.html',
  'package.json',
]

const UI_BANNED_PATTERNS = [
  { name: 'layout-spacing', regex: /\bspace-[xy]-/ },
  {
    name: 'raw-palette-color',
    regex:
      /\b(?:text|bg|border|ring)-(?:emerald|green|red|blue|amber|yellow|slate|gray|zinc|neutral|stone|indigo|violet|purple|pink|rose|orange|cyan|teal|sky)-\d{2,3}\b/,
  },
  { name: 'manual-dark-override', regex: /\bdark:(?:bg|text)-/ },
  { name: 'banned-dialog', regex: /<Dialog\b/ },
  { name: 'banned-select-trigger', regex: /<SelectTrigger\b/ },
]

const BRAND_BANNED_PATTERNS = [
  { name: 'brand-leftover', regex: /Kanadroute/i },
  { name: 'domain-leftover', regex: /2OAPI/i },
  { name: 'token-prefix-leftover', regex: /sk-kr-/i },
  { name: 'css-prefix-leftover', regex: /\bkr-/ },
]

const SCAN_EXTS = new Set(['.ts', '.tsx', '.js', '.mjs', '.css', '.html', '.json'])

function collectFiles(target) {
  const full = path.join(ROOT, target)
  if (!fs.existsSync(full)) return []
  const stat = fs.statSync(full)
  if (stat.isFile()) return [full]
  const results = []
  for (const entry of fs.readdirSync(full, { withFileTypes: true })) {
    if (entry.name === 'node_modules' || entry.name === 'dist') continue
    const next = path.join(full, entry.name)
    if (entry.isDirectory()) {
      results.push(...collectFiles(path.relative(ROOT, next)))
    } else if (SCAN_EXTS.has(path.extname(entry.name))) {
      results.push(next)
    }
  }
  return results
}

function scanFile(filePath, patterns) {
  const rel = path.relative(ROOT, filePath).replace(/\\/g, '/')
  const lines = fs.readFileSync(filePath, 'utf8').split(/\r?\n/)
  const hits = []
  lines.forEach((line, idx) => {
    for (const rule of patterns) {
      if (rule.regex.test(line)) {
        hits.push(`${rel}:${idx + 1}: [${rule.name}] ${line.trim()}`)
      }
    }
  })
  return hits
}

const uiFiles = Array.from(new Set(UI_RULE_TARGETS.flatMap(collectFiles))).filter(
  (f) => !path.relative(ROOT, f).replace(/\\/g, '/').startsWith('src/components/ui/'),
)

const brandFiles = Array.from(
  new Set([...uiFiles, ...BRAND_CHECK_EXTRAS.flatMap(collectFiles)]),
)

const violations = [
  ...uiFiles.flatMap((file) => scanFile(file, UI_BANNED_PATTERNS)),
  ...brandFiles.flatMap((file) => scanFile(file, BRAND_BANNED_PATTERNS)),
]

if (violations.length > 0) {
  for (const v of violations) {
    console.error(v)
  }
  console.error(`\nFound ${violations.length} violation(s).`)
  process.exit(1)
}

console.log('SHADCN_AUDIT_CLEAN')
