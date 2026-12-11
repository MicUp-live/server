// Browser-free Help Center check/generator.
//   node scripts/help-center/cli.js            validate manifest, screenshots, SEO tags, and links
//   node scripts/help-center/cli.js --out DIR  also write the generated site files under DIR
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { generateHelpCenter } from './build.js'
import { validateHelpCenter } from './validate.js'

const WEB_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')
const PUBLIC_DIR = path.join(WEB_ROOT, 'public')

function parseOutDir(argv) {
    const at = argv.indexOf('--out')
    if (at === -1) return null
    if (!argv[at + 1]) throw new Error('--out needs a directory')
    return path.resolve(argv[at + 1])
}

function writeFiles(outDir, files) {
    for (const [name, content] of files) {
        const target = path.join(outDir, name)
        fs.mkdirSync(path.dirname(target), { recursive: true })
        fs.writeFileSync(target, content)
    }
}

function main(argv) {
    const outDir = parseOutDir(argv)
    const { entries, files } = generateHelpCenter(PUBLIC_DIR)
    const problems = validateHelpCenter({ files, publicDir: PUBLIC_DIR })
    if (problems.length) {
        console.error(`Help Center validation failed:\n  ${problems.join('\n  ')}`)
        process.exitCode = 1
        return
    }
    if (outDir) writeFiles(outDir, files)
    const where = outDir ? ` and wrote them to ${outDir}` : ''
    console.log(`Help Center OK: ${entries.length} walkthroughs, ${files.size} generated files${where}.`)
}

try {
    main(process.argv.slice(2))
} catch (err) {
    console.error(err.message)
    process.exitCode = 1
}
