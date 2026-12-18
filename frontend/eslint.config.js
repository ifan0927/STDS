// @ts-check
const eslint = require('@eslint/js');
const { defineConfig } = require('eslint/config');
const tseslint = require('typescript-eslint');
const angular = require('angular-eslint');

// Project rules from .claude/skills/stds-ui-layout/SKILL.md ("Project rules")
// that lint can see. CSS, file layout and screen copy are checked by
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
    files: ['src/app/pages/**/*.ts', 'src/app/layout/**/*.ts'],
    rules: {
      'no-restricted-syntax': ['error', ...formatSyntax, componentStyleSyntax],
    },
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
    rules: { 'no-restricted-syntax': 'off' },
  },
  {
    files: ['**/*.html'],
    extends: [angular.configs.templateRecommended, angular.configs.templateAccessibility],
    rules: {},
  },
  // Rule 3: no inline styles in page or layout templates (inline templates included).
  {
    files: ['src/app/pages/**/*.html', 'src/app/layout/**/*.html'],
    rules: {
      'no-restricted-syntax': [
        'error',
        ...[
          "TextAttribute[name='style']",
          'BoundAttribute[name=/^(style|ngStyle)$/]',
          'BoundAttribute[keySpan.details=/^style\\./]',
        ].map((selector) => ({
          selector,
          message:
            'No inline styles in pages or layout. Use a template from src/app/templates/ or an ng-zorro input (nzWidth, nzAlign, ...).',
        })),
      ],
    },
  },
]);
