// ADR 0004. Run from the directory containing the package.json to check.
import { readFileSync } from 'node:fs';
import ts from 'typescript';

const rules = [
  {
    message: 'No other UI component libraries. Use ng-zorro-antd (ADR 0004).',
    packages: [
      '@angular/material',
      '@ng-bootstrap/ng-bootstrap',
      'ngx-bootstrap',
      'primeng',
      '@ionic/angular',
      '@nebular/theme',
      '@nebular/auth',
      '@clr/angular',
      '@clr/ui',
      '@coreui/angular',
      'devextreme-angular',
      'igniteui-angular',
      'ag-grid-angular',
      '@swimlane/ngx-datatable',
      '@ng-select/ng-select',
      '@ng-matero/extensions',
      'ng-devui',
      'bootstrap',
      'ng-zorro-antd-mobile',
      '@taiga-ui/core',
      '@taiga-ui/kit',
      '@taiga-ui/legacy',
      '@po-ui/ng-components',
      '@po-ui/ng-templates',
      'antd',
      '@mui/material',
      '@mui/joy',
      '@chakra-ui/react',
      '@mantine/core',
      'react-bootstrap',
      'primereact',
      'primevue',
      'vuetify',
      'element-plus',
    ],
    prefixes: ['@angular/material-', '@progress/kendo-angular-', '@syncfusion/ej2-angular-'],
  },
  {
    message: 'No state management libraries. Use Angular signals (ADR 0004).',
    packages: [
      '@datorama/akita',
      '@datorama/akita-ng-entity-service',
      '@ngneat/elf',
      'redux',
      '@reduxjs/toolkit',
      'react-redux',
      'mobx',
      'mobx-angular',
      'zustand',
      'recoil',
      'jotai',
      'valtio',
      'xstate',
      '@xstate/store',
      'nanostores',
      'pinia',
      'vuex',
      '@rx-angular/state',
      '@tanstack/angular-query',
      '@tanstack/angular-query-experimental',
      '@tanstack/angular-query-persist-client',
      '@tanstack/angular-store',
      '@tanstack/query-core',
    ],
    prefixes: ['@ngrx/', '@ngxs/', '@ngneat/elf-'],
  },
  {
    message:
      'No extra HTTP clients. ADR 0004 specifies Angular HttpClient. Call the backend through the generated client in src/app/api/generated (make generate).',
    packages: [
      'axios',
      'needle',
      'alova',
      'ky',
      'ky-universal',
      'got',
      'superagent',
      'request',
      'request-promise',
      'request-promise-native',
      'node-fetch',
      'cross-fetch',
      'isomorphic-fetch',
      'whatwg-fetch',
      'unfetch',
      'undici',
      'ofetch',
      'wretch',
      'redaxios',
      'apisauce',
      'fetch-ponyfill',
    ],
    prefixes: [],
  },
];

function ruleFor(name) {
  return rules.find(
    ({ packages, prefixes }) =>
      packages.includes(name) || prefixes.some((prefix) => name.startsWith(prefix)),
  );
}

const sections = ['dependencies', 'devDependencies', 'optionalDependencies', 'peerDependencies'];
const path = 'package.json';
const file = ts.parseJsonText(path, readFileSync(path, 'utf8'));
for (const section of file.statements[0].expression.properties) {
  if (!sections.includes(section.name.text)) continue;
  for (const entry of section.initializer.properties) {
    // npm aliases declare the actual package as npm:<name>[@version].
    const alias = /^npm:((?:@[^/]+\/)?[^@]+)/.exec(entry.initializer.text);
    const name = alias && !ruleFor(entry.name.text) ? alias[1] : entry.name.text;
    const rule = ruleFor(name);
    if (rule) {
      const line = file.getLineAndCharacterOfPosition(entry.name.getStart(file)).line + 1;
      console.log(`${path}:${line}: ${name}: ${rule.message}`);
      process.exitCode = 1;
    }
  }
}
