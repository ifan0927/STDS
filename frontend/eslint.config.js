// @ts-check
const eslint = require('@eslint/js');
const { defineConfig } = require('eslint/config');
const tseslint = require('typescript-eslint');
const angular = require('angular-eslint');

// Project rules from .claude/skills/stds-ui-layout/SKILL.md ("Project rules")
// that lint can see. CSS, file layout and screen copy patterns are checked by
// scripts/check-ui-rules.mjs instead. Each message says what to do instead.
// ESLint replaces (does not merge) a rule's options when a later block sets
// the same rule, so the option lists are built from these pieces.

const formatMessage =
  'Show dates, times and amounts with formatDateTime/formatDate/formatMoney from core/format.ts.';

// Rule 6: dates, times and amounts only through core/format.ts.
const formatImports = {
  name: '@angular/common',
  importNames: [
    'DatePipe',
    'CurrencyPipe',
    'DecimalPipe',
    'PercentPipe',
    'formatDate',
    'formatCurrency',
    'formatNumber',
    'formatPercent',
  ],
  message: formatMessage,
};
const commonModuleImport = {
  name: '@angular/common',
  importNames: ['CommonModule'],
  message:
    'Import only the directives you use (e.g. NgTemplateOutlet); CommonModule brings the date and number pipes. ' +
    formatMessage,
};
const formatSyntax = [
  {
    selector: 'CallExpression[callee.property.name=/^toLocale(Date|Time)?String$/]',
    message: formatMessage,
  },
  { selector: "MemberExpression[object.name='Intl']", message: formatMessage },
];

// Rule 6: backend calls only through the generated client.
const backendMessage =
  'Call the backend through the generated client in src/app/api/generated (make generate).';
const httpClientImport = {
  name: '@angular/common/http',
  importNames: ['HttpClient'],
  message: backendMessage,
};

// Rule 3: no styles in page or layout components; they belong in a template.
const componentStyleSyntax = {
  selector:
    "Decorator[expression.callee.name='Component'] Property[key.name=/^(styles|styleUrls?)$/]",
  message:
    'Pages and layout carry no CSS. Use a template from src/app/templates/ (or add an input or a small template there).',
};

// Match the original name even when an import is aliased or namespace-qualified.
const feedbackSyntax = [
  {
    selector: "Identifier[name='NzModalService']",
    message: 'Use ConfirmDialog for confirmations or DialogForm for edits.',
  },
  {
    selector: "Identifier[name='NzNotificationService']",
    message: 'Use NzMessageService for action feedback or nz-alert for form errors.',
  },
];

// ADR 0031: reserve the test injection token even in aliased imports,
// re-exports and namespace access. Keep this independent of page syntax rules.
const checksModule = String.raw`/contract-checks(\.[jt]s)?$/`;
const restrictedSchemas = [
  "Identifier[name='generatedSchemas']",
  "Literal[value='generatedSchemas']",
  "TemplateElement[value.cooked='generatedSchemas']",
  `ExportAllDeclaration[source.value=${checksModule}]`,
  `ImportDeclaration[source.value=${checksModule}] > ImportNamespaceSpecifier`,
  `ImportExpression[source.value=${checksModule}]`,
  `ImportExpression > TemplateLiteral > TemplateElement[value.cooked=${checksModule}]`,
].join(', ');

/** @type {import('eslint').Rule.RuleModule} */
const testSchemasOnly = {
  create(context) {
    return {
      [restrictedSchemas](node) {
        context.report({
          node,
          message: 'Only specs may use generatedSchemas. Use contractChecks instead.',
        });
      },
    };
  },
};

const validationMessage = 'Use contractChecks from core instead of page validation.';
const builderGroup = 'CallExpression[callee.property.name=/^(group|record)$/]';
const formsImport = 'ImportDeclaration[source.value="@angular/forms"]';
const signalsImport = 'ImportDeclaration[source.value="@angular/forms/signals"]';
const formClasses = ['Control', 'Group', 'Array', 'Record'].flatMap((kind) => [
  `Form${kind}`,
  `UntypedForm${kind}`,
]);
// Match the receiver or a wrapped operand, never the callee of value().
const fieldValue =
  ':matches(Identifier[name="value"], MemberExpression[property.name="value"], CallExpression[callee.property.name="getRawValue"])';
const expressionWrapper =
  ':matches(ChainExpression, TSNonNullExpression, TSAsExpression, TSSatisfiesExpression)';
const fallback = ':matches(LogicalExpression[operator="??"], LogicalExpression[operator="||"])';
const fieldSources = [
  `MemberExpression > ${fieldValue}.object`,
  `${expressionWrapper} > ${fieldValue}.expression`,
  `${fallback} > ${fieldValue}`,
];
const fieldAccess = `:has(${fieldSources.join(', ')})`;
const fieldOperand = `:matches(${fieldValue}, :matches(MemberExpression, CallExpression, ${expressionWrapper}, ${fallback})${fieldAccess})`;
const fieldLength = `:matches(MemberExpression[property.name="length"], ChainExpression[expression.property.name="length"])${fieldAccess}`;
const validationSyntax = [
  // Keep constructors visible to the argument checks below.
  `${formsImport} > ImportNamespaceSpecifier`,
  ...formClasses.map(
    (name) => `${formsImport} > ImportSpecifier[imported.name="${name}"][local.name!="${name}"]`,
  ),
  `${signalsImport} > ImportNamespaceSpecifier`,
  `${signalsImport} > ImportSpecifier[imported.name=/^(required|email|pattern|min|max|minLength|maxLength|minDate|maxDate|validate|validateAsync|validateHttp|validateTree|validateStandardSchema)$/]`,
  'Identifier[name=/^(Validators|ValidationErrors|ValidatorFn|AsyncValidatorFn|NG_VALIDATORS|NG_ASYNC_VALIDATORS)$/]',
  'MemberExpression[property.name=/^(setErrors|addValidators|setValidators|addAsyncValidators|setAsyncValidators|safeParse|test|match)$/]',
  ...[
    'NewExpression[callee.name=/^(Untyped)?Form(Control|Group|Array|Record)$/]',
    'CallExpression[callee.property.name=/^(control|group|array|record)$/]',
  ].flatMap((call) => [
    `${call} > SpreadElement.arguments`,
    `${call} > .arguments:nth-child(2):not(ObjectExpression)`,
    `${call} > .arguments:nth-child(3)`,
  ]),
  // Inspect group and record configs where they are declared.
  `${builderGroup} > .arguments:first-child:not(ObjectExpression)`,
  // A builder entry is either a control or [initialValue, ...validators].
  `${builderGroup} > ObjectExpression.arguments:first-child > Property > ArrayExpression.value > .elements:not(:first-child)`,
  'CallExpression[callee.property.name="array"] > ArrayExpression.arguments:first-child > ArrayExpression.elements > .elements:not(:first-child)',
  'Property[key.name=/^(validators?|asyncValidators?)$/]',
  'Property[key.value=/^(validators?|asyncValidators?)$/]',
  `BinaryExpression[operator=/^(<|>|<=|>=|===|!==|==|!=)$/] > ${fieldLength}`,
  `BinaryExpression[operator=/^(===|!==|==|!=)$/]:matches([left.value=""], [right.value=""]) > ${fieldOperand}`,
  `UnaryExpression[operator="!"] > ${fieldOperand}`,
  'ImportDeclaration[source.value=/^zod(\\/|$)/]',
].map((selector) => ({ selector, message: validationMessage }));

const pageFiles = ['src/app/pages/**/*.ts', 'src/app/layout/**/*.ts'];
const pageSyntax = [...formatSyntax, componentStyleSyntax, ...feedbackSyntax];
const chineseText = /[\p{Script=Han}\u3000-\u303f\uff01-\uff60]/u;
const screenTextSyntax = {
  selector: `ClassBody Literal[value=${chineseText}], ClassBody TemplateElement[value.cooked=${chineseText}]`,
  message: 'Move screen text to a named constant or a named function at the top of the file.',
};

const replacements = new Map([
  ['nz-table', 'app-list or app-panel-table'],
  ['nz-card', 'app-panel'],
  ['nz-layout', 'app-shell'],
  ['nz-header', 'app-shell or app-page-frame'],
  ['nz-popconfirm', 'ConfirmDialog'],
]);

// Angular represents both element and directive selectors, and inserts
// intermediate nodes for control flow. Check the full chain of ancestors.
/** @typedef {import('@angular/compiler').TmplAstElement} TemplateElement */
/** @param {TemplateElement} node */
function selectors(node) {
  return [node.name, ...node.attributes.map((a) => a.name), ...node.inputs.map((a) => a.name)];
}

/** @type {import('eslint').Rule.RuleModule} */
const rowActions = {
  create(context) {
    const row = "Element[name='app-row-actions']";
    const type = ":matches(TextAttribute, BoundAttribute)[name='nzType']";
    return {
      [`${row} Element > ${type}`](node) {
        const parent = context.sourceCode.getAncestors(node).at(-1);
        const element = /** @type {TemplateElement} */ (/** @type {unknown} */ (parent));
        if (!selectors(element).includes('nz-button')) return;
        context.report({
          node,
          message: 'Use default buttons inside app-row-actions. Omit nzType.',
        });
      },
    };
  },
};

const columnAdvice = 'Pick a column type first. Override only when no type fits.';

/** @param {TemplateElement} element */
function columnError(element) {
  const attrs = [...element.attributes, ...element.inputs];
  const width = attrs.find((a) => a.name === 'appColumnWidth');
  const column = attrs.find((a) => a.name === 'appColumn');
  if (width) {
    const reason = element.attributes.find((a) => a.name === 'appColumnReason');
    if (!reason?.value.trim()) {
      return 'appColumnWidth requires a non-blank static appColumnReason.';
    }
  } else if (column) {
    const value = typeof column.value === 'string' ? column.value : column.valueSpan?.toString();
    if (!value?.trim() || /^(['"`])\s*\1$/.test(value.trim())) {
      return 'An empty appColumn requires appColumnWidth.';
    }
  }
  return null;
}

/** @type {import('eslint').Rule.RuleModule} */
const pageLayout = {
  create(context) {
    return {
      /** @param {import('estree').Node} node */
      Element(node) {
        const element = /** @type {TemplateElement} */ (/** @type {unknown} */ (node));
        // ESLint types getAncestors as ESTree even for the Angular parser.
        const parents = /** @type {{type: string}[]} */ (context.sourceCode.getAncestors(node));
        const ancestors = parents.filter(
          /** @returns {a is TemplateElement & {type: 'Element'}} */
          (a) => a.type === 'Element',
        );
        const inForm = ancestors.some((a) => a.name === 'form' || a.name === 'app-form-page');
        if (context.filename.includes('/pages/')) {
          if (element.name === 'nz-alert') {
            const alert = element.sourceSpan.toString();
            const guarded = parents.some((parent, index) => {
              const condition = parent.expression?.source?.trim();
              if (!condition) return false;
              if (condition.includes('outcomeUnknown')) return true;
              // Look for a preceding @let in the enclosing template scopes.
              for (let i = index - 1; i >= 0; i--) {
                const scope = parents[i];
                const alias = (scope.templateNodes ?? scope.children)?.find(
                  (child) =>
                    child.type === 'LetDeclaration' &&
                    child.name === condition &&
                    child.sourceSpan.start.offset < parent.sourceSpan.start.offset,
                );
                if (alias) return alias.value.source.includes('outcomeUnknown');
              }
              return false;
            });
            if (
              guarded ||
              /outcomeUnknown|無法確認是否已|重新讀取確認|重新送出|\.resend\b/.test(alert)
            ) {
              context.report({
                node,
                message: 'Use app-panel-form or app-form-page for unknown outcomes.',
              });
            }
          }
          const error = columnError(element);
          if (error) {
            context.report({ node, message: `${error} ${columnAdvice}` });
          }
          for (const attr of [...element.attributes, ...element.inputs]) {
            // Angular normalizes [attr.width] and [style.width.px] to width.
            // The inline style rule already covers style bindings.
            if (
              /^(th|td|col)$/i.test(element.name) &&
              /^(nzWidth|width)$/i.test(attr.name) &&
              !attr.keySpan?.toString().startsWith('style.')
            ) {
              context.report({
                node,
                message: `Use appColumn on th instead of ${attr.name}. ${columnAdvice}`,
              });
            }
            // The row limit is a required component input.
            if (element.name === 'app-repeatable-rows' && attr.keySpan?.toString() === 'max') {
              continue;
            }
            // Allow a native cap bound to a named limit, not Angular's validator.
            if (
              attr.keySpan?.toString().toLowerCase() === 'attr.maxlength' &&
              /^[A-Za-z_$][\w$]*$/.test(attr.valueSpan?.toString() ?? '')
            ) {
              continue;
            }
            if (/^(required|pattern|minlength|maxlength|min|max|email)$/i.test(attr.name)) {
              context.report({ node, message: validationMessage });
            }
          }
        }
        for (const name of selectors(element)) {
          const replacement = replacements.get(name);
          if (replacement) {
            context.report({ node, message: `Use ${replacement} instead of ${name}.` });
          }
          if ((name === 'nz-row' || name === 'nz-col') && !inForm) {
            context.report({
              node,
              message: `Use app-grid for blocks. ${name} is only allowed inside a form.`,
            });
          }
        }
        const block = ['app-panel', 'app-list', 'app-grid', 'app-form-page'].includes(element.name);
        const inFormDirective = ancestors.some((a) =>
          [...a.attributes, ...a.inputs].some(
            ({ name }) => name === 'nz-form' || name === 'formGroup',
          ),
        );
        if (block && (inForm || inFormDirective)) {
          context.report({
            node,
            message: `Keep ${element.name} outside forms. Use app-form-section to group fields.`,
          });
        }
        if (element.name === 'app-form-page' && ancestors.some((a) => a.name === 'app-panel')) {
          context.report({
            node,
            message: 'Remove the outer app-panel. app-form-page provides one.',
          });
        }
        if (block && ancestors.some((a) => selectors(a).includes('nz-flex'))) {
          context.report({ node, message: 'Use app-grid instead of nz-flex to arrange blocks.' });
        }
      },
    };
  },
};

module.exports = defineConfig([
  // Generated from api/openapi.yaml by orval (`npm run generate`); not hand-written.
  { ignores: ['src/app/api/generated/'] },
  {
    files: ['**/*.ts'],
    extends: [
      eslint.configs.recommended,
      tseslint.configs.recommended,
      tseslint.configs.stylistic,
      angular.configs.tsRecommended,
    ],
    processor: angular.processInlineTemplates,
    rules: {
      '@angular-eslint/directive-selector': [
        'error',
        {
          type: 'attribute',
          prefix: 'app',
          style: 'camelCase',
        },
      ],
      '@angular-eslint/component-selector': [
        'error',
        {
          type: 'element',
          prefix: 'app',
          style: 'kebab-case',
        },
      ],
    },
  },
  {
    files: ['**/*.ts'],
    ignores: ['**/*.spec.ts', 'src/app/core/contract-checks.ts'],
    plugins: { stdsContract: { rules: { 'test-schemas-only': testSchemasOnly } } },
    rules: { 'stdsContract/test-schemas-only': 'error' },
  },
  // App code (not e2e: Playwright's own request API is fine there).
  {
    files: ['src/**/*.ts'],
    rules: {
      'no-restricted-imports': [
        'error',
        { paths: [httpClientImport, formatImports, commonModuleImport] },
      ],
      'no-restricted-globals': [
        'error',
        { name: 'fetch', message: backendMessage },
        { name: 'XMLHttpRequest', message: backendMessage },
      ],
      'no-restricted-properties': [
        'error',
        { object: 'window', property: 'fetch', message: backendMessage },
        { object: 'globalThis', property: 'fetch', message: backendMessage },
      ],
      'no-restricted-syntax': ['error', ...formatSyntax],
      // Rule 7, counted like the skill's `wc -l`.
      'max-lines': [
        'error',
        {
          max: 250,
          skipBlankLines: false,
          skipComments: false,
        },
      ],
    },
  },
  {
    files: pageFiles,
    rules: { 'no-restricted-syntax': ['error', ...pageSyntax] },
  },
  {
    files: pageFiles,
    ignores: ['**/*.spec.ts'],
    rules: { 'no-restricted-syntax': ['error', ...pageSyntax, screenTextSyntax] },
  },
  {
    files: ['src/app/pages/**/*.ts'],
    ignores: ['**/*.spec.ts'],
    rules: {
      'no-restricted-syntax': ['error', ...pageSyntax, screenTextSyntax, ...validationSyntax],
    },
  },
  {
    files: ['src/app/templates/**/*.ts', 'src/app/core/**/*.ts'],
    ignores: ['**/*.spec.ts'],
    rules: { 'no-restricted-syntax': ['error', ...formatSyntax, screenTextSyntax] },
  },
  // Tests drive HTTP through HttpClient and HttpTestingController, and may be long.
  {
    files: ['src/**/*.spec.ts'],
    rules: {
      'no-restricted-imports': ['error', { paths: [formatImports, commonModuleImport] }],
      'no-restricted-globals': 'off',
      'no-restricted-properties': 'off',
      'max-lines': 'off',
    },
  },
  // The one place that formats dates, times and amounts.
  {
    files: ['src/app/core/format.ts'],
    rules: { 'no-restricted-syntax': ['error', screenTextSyntax] },
  },
  {
    files: ['**/*.html'],
    extends: [angular.configs.templateRecommended, angular.configs.templateAccessibility],
    plugins: { stdsButtons: { rules: { 'row-actions': rowActions } } },
    rules: { 'stdsButtons/row-actions': 'error' },
  },
  // Rule 3: no inline styles in page or layout templates (inline templates included).
  {
    files: ['src/app/pages/**/*.html', 'src/app/layout/**/*.html'],
    plugins: { stds: { rules: { 'page-layout': pageLayout } } },
    rules: {
      'stds/page-layout': 'error',
      'no-restricted-syntax': [
        'error',
        ...[
          "TextAttribute[name='style']",
          'BoundAttribute[name=/^(style|ngStyle)$/]',
          'BoundAttribute[keySpan.details=/^style\\./]',
        ].map((selector) => ({
          selector,
          message:
            'No inline styles in pages or layout. Use a template from src/app/templates/ or an ng-zorro input (nzAlign, nzGap, ...).',
        })),
      ],
    },
  },
]);
