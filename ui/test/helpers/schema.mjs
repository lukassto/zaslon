// A small JSON Schema checker for the subset the dashboard contract uses: type, properties, required,
// additionalProperties, enum, const, items, oneOf, $ref, minimum, maximum and the date-time format.
/**
 * @param {any} schema
 * @param {any} value
 * @param {any} root The document, for `$ref`.
 * @param {string} [path]
 * @returns {string[]} Problems, empty when the value fits.
 */
export function check(schema, value, root, path = '$') {
  if (schema.$ref) return check(root.$defs[schema.$ref.split('/').pop()], value, root, path);
  if (schema.oneOf) {
    const results = schema.oneOf.map((/** @type {any} */ s) => check(s, value, root, path));
    return results.some((/** @type {string[]} */ r) => r.length === 0) ? [] : [`${path}: matches none of ${schema.oneOf.length} alternatives (${results.map((/** @type {string[]} */ r) => r[0]).join(' | ')})`];
  }
  if ('const' in schema && value !== schema.const) return [`${path}: expected ${JSON.stringify(schema.const)}`];
  if (schema.enum && !schema.enum.includes(value)) return [`${path}: ${JSON.stringify(value)} is not one of ${JSON.stringify(schema.enum)}`];
  const t = schema.type;
  if (t === 'null') return value === null ? [] : [`${path}: expected null`];
  if (t === 'array') {
    if (!Array.isArray(value)) return [`${path}: expected an array`];
    return value.flatMap((v, i) => check(schema.items, v, root, `${path}[${i}]`));
  }
  if (t === 'object') return checkObject(schema, value, root, path);
  return checkScalar(schema, value, path);
}

/** @param {any} schema @param {any} value @param {any} root @param {string} path */
function checkObject(schema, value, root, path) {
  if (value === null || typeof value !== 'object' || Array.isArray(value)) return [`${path}: expected an object`];
  const props = schema.properties ?? {};
  /** @type {string[]} */
  const out = [];
  for (const k of schema.required ?? []) if (!(k in value)) out.push(`${path}: missing ${k}`);
  for (const [k, v] of Object.entries(value)) {
    if (props[k]) out.push(...check(props[k], v, root, `${path}.${k}`));
    else if (schema.additionalProperties === false) out.push(`${path}: unexpected member ${k}`);
  }
  return out;
}

/** @param {any} schema @param {any} value @param {string} path */
function checkScalar(schema, value, path) {
  const t = schema.type;
  const ok = t === 'integer' ? Number.isInteger(value) : t === 'number' ? typeof value === 'number' : t === 'string' ? typeof value === 'string' : t === 'boolean' ? typeof value === 'boolean' : true;
  if (!ok) return [`${path}: expected ${t}, got ${JSON.stringify(value)}`];
  if (schema.minimum !== undefined && value < schema.minimum) return [`${path}: below ${schema.minimum}`];
  if (schema.maximum !== undefined && value > schema.maximum) return [`${path}: above ${schema.maximum}`];
  if (schema.format === 'date-time' && Number.isNaN(Date.parse(value))) return [`${path}: not a date-time`];
  return [];
}
