import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)
const webRoot = path.resolve(__dirname, '..')
const srcDir = path.resolve(webRoot, 'src')
const tokensFile = path.resolve(srcDir, 'styles/tokens.css')

if (!fs.existsSync(tokensFile)) {
    console.error(`Error: Tokens file not found at ${tokensFile}`)
    process.exit(1)
}

// 1. Extract defined tokens from tokens.css
function collectDefinedTokens(text, targetSet) {
    const tokenRegex = /--[a-zA-Z0-9_-]+/g
    let match
    while ((match = tokenRegex.exec(text)) !== null) {
        let i = tokenRegex.lastIndex
        while (i < text.length && /\s/.test(text[i])) {
            i++
        }
        if (text[i] === ':') {
            targetSet.add(match[0])
        }
    }
}

const tokensContent = fs.readFileSync(tokensFile, 'utf8')
const definedTokens = new Set()
collectDefinedTokens(tokensContent, definedTokens)

console.log(`Found ${definedTokens.size} declared tokens in tokens.css`)

// 2. Allowlist for hardcoded color checks (tokens.css, SVG assets, icon files, tests)
const colorAllowlistedRelPaths = new Set([
    'src/styles/tokens.css',
    'src/components/BrandIcon.jsx',
    'src/components/EmotionSymbols.jsx',
])

const fileExtensions = new Set(['.jsx', '.js', '.css', '.html'])
const colorCheckExtensions = new Set(['.jsx', '.js', '.css'])
const undeclaredUsages = []
const hardcodedColors = []
let ignoredColorLines = 0

function isColorAllowlisted(relPath) {
    if (colorAllowlistedRelPaths.has(relPath)) return true
    if (relPath.endsWith('.svg')) return true
    if (relPath.endsWith('.test.js') || relPath.endsWith('.test.jsx')) return true
    return false
}

const VALID_HEX_LENGTHS = new Set([3, 4, 6, 8])
const HEX_PREFIX_CHARS = new Set([' ', '\t', ':', ',', '(', '=', "'", '"', '`', '['])
const HEX_SUFFIX_CHARS = new Set([' ', '\t', ';', ',', ')', "'", '"', '`', ']', '}'])

// Strip comments and non-color #fragments (URL anchors, SVG url(#id), CSS ID selectors)
function sanitizeLineForColorScan(line) {
    let cleaned = line
        .replace(/\/\*.*?\*\//g, '')
        .replace(/\{\/\*.*?\*\/\}/g, '')
    const commentIdx = cleaned.indexOf('//')
    if (commentIdx !== -1) {
        cleaned = cleaned.slice(0, commentIdx)
    }
    return cleaned
        .replace(/url\(#[^)]+\)/g, '')
        .replace(/(?:href|xlink:href)=["']#[^"']*["']/g, '')
        .replace(/['"`]#\s*['"`]/g, '')
}

function scanTarget(targetPath) {
    const stat = fs.statSync(targetPath)
    if (stat.isDirectory()) {
        const entries = fs.readdirSync(targetPath, { withFileTypes: true })
        for (const entry of entries) {
            scanTarget(path.join(targetPath, entry.name))
        }
    } else if (fileExtensions.has(path.extname(targetPath))) {
        checkFile(targetPath)
    }
}

function collectUndeclaredTokens(line, lineNumber, relPath, localDefined) {
    const varRegex = /var\(\s*(--[a-zA-Z0-9_-]+)/g
    let varMatch
    while ((varMatch = varRegex.exec(line)) !== null) {
        const tokenName = varMatch[1]
        if (!localDefined.has(tokenName)) {
            undeclaredUsages.push({
                file: relPath,
                line: lineNumber,
                token: tokenName,
                snippet: line.trim(),
            })
        }
    }
}

function isValidHexMatch(cleaned, match) {
    if (!VALID_HEX_LENGTHS.has(match[1].length)) return false
    const before = match.index === 0 ? '' : cleaned[match.index - 1]
    const after = cleaned[match.index + match[0].length] || ''
    return (before === '' || HEX_PREFIX_CHARS.has(before)) && (after === '' || HEX_SUFFIX_CHARS.has(after))
}

function findHardcodedColors(cleaned) {
    const hexColorRegex = /#([0-9a-fA-F]{3,8})/g
    const fnColorRegex = /\b(?:rgba?|hsla?)\s*\(/g
    const found = []

    let hexMatch
    while ((hexMatch = hexColorRegex.exec(cleaned)) !== null) {
        if (isValidHexMatch(cleaned, hexMatch)) {
            found.push(hexMatch[0])
        }
    }

    let fnMatch
    while ((fnMatch = fnColorRegex.exec(cleaned)) !== null) {
        found.push(`${fnMatch[0].slice(0, -1).trimEnd()}(...)`)
    }
    return found
}

function checkFile(filePath) {
    const content = fs.readFileSync(filePath, 'utf8')
    const relPath = path.relative(webRoot, filePath).replaceAll('\\', '/')
    const ext = path.extname(filePath)
    const lines = content.split('\n')

    const localDefined = new Set(definedTokens)
    collectDefinedTokens(content, localDefined)

    const checkColors = colorCheckExtensions.has(ext) && !isColorAllowlisted(relPath)
    let inBlockComment = false

    lines.forEach((line, idx) => {
        collectUndeclaredTokens(line, idx + 1, relPath, localDefined)
        if (!checkColors) return

        const trimmed = line.trim()
        if (inBlockComment) {
            if (trimmed.includes('*/')) inBlockComment = false
            return
        }
        if (trimmed.startsWith('/*') && !trimmed.includes('*/')) {
            inBlockComment = true
            return
        }
        if (trimmed.startsWith('//') || trimmed.startsWith('*') || trimmed.startsWith('{/*')) {
            return
        }
        if (line.includes('check-tokens-ignore:')) {
            ignoredColorLines++
            return
        }

        const found = findHardcodedColors(sanitizeLineForColorScan(line))
        if (found.length > 0) {
            hardcodedColors.push({
                file: relPath,
                line: idx + 1,
                matches: found.join(', '),
                snippet: trimmed,
            })
        }
    })
}

const cliTargets = process.argv.slice(2).map((arg) => {
    const fromCwd = path.resolve(process.cwd(), arg)
    if (fs.existsSync(fromCwd)) return fromCwd
    return path.resolve(webRoot, arg)
})
const targets = cliTargets.length > 0 ? cliTargets : [srcDir]

for (const target of targets) {
    if (!fs.existsSync(target)) {
        console.error(`Error: Target path not found: ${target}`)
        process.exit(1)
    }
    scanTarget(target)
}

let hasFailure = false

if (undeclaredUsages.length > 0) {
    hasFailure = true
    console.error(`\n❌ Found ${undeclaredUsages.length} undeclared CSS token reference(s):`)
    undeclaredUsages.forEach((u) => {
        console.error(`  ${u.file}:${u.line} - Unknown token: "${u.token}"\n    ${u.snippet}`)
    })
    console.error('\nPlease define all tokens in src/styles/tokens.css before referencing them.')
}

if (hardcodedColors.length > 0) {
    hasFailure = true
    console.error(`\n❌ Found ${hardcodedColors.length} hardcoded color literal(s) outside tokens.css:`)
    hardcodedColors.forEach((c) => {
        console.error(`  ${c.file}:${c.line} - Hardcoded color (${c.matches})\n    ${c.snippet}`)
    })
    console.error('\nPlease replace hardcoded hex/rgb/rgba/hsl colors with tokens from src/styles/tokens.css.')
}

if (hasFailure) {
    process.exit(1)
}

const ignoreNote = ignoredColorLines > 0 ? ` (${ignoredColorLines} explicitly ignored line(s))` : ''
console.log(`✅ Token Contract Enforced: All CSS variables declared and zero hardcoded color violations${ignoreNote}.`)
