// The tests and their configuration run in Node, but the project has no
// Node type definitions (@types/node); this is the one Node global they use.
declare const process: { readonly env: Readonly<Record<string, string | undefined>> };
