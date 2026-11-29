const fs = require('node:fs');
const crypto = require('node:crypto');
const [file, dictionaryFile, inputHash, outputHash] = process.argv.slice(2);
const sha256 = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
const input = fs.readFileSync(file);
if (sha256(input) !== inputHash) throw new Error('Pi translation base SHA-256 mismatch');
let text = input.toString('utf8');
for (const [source, translated] of JSON.parse(fs.readFileSync(dictionaryFile, 'utf8'))) {
  const literal = JSON.stringify(source);
  const index = text.indexOf(literal);
  if (index < 0 || text.indexOf(literal, index + literal.length) !== -1) {
    throw new Error(`Pi translation requires exactly one match for ${literal}`);
  }
  text = text.slice(0, index) + JSON.stringify(translated) + text.slice(index + literal.length);
}
if (sha256(text) !== outputHash) throw new Error('Pi translation result SHA-256 mismatch');
fs.writeFileSync(file, text, 'utf8');
