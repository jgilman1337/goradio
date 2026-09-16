import js from "@eslint/js";
import eslintConfigPrettier from "eslint-config-prettier";
import unusedImports from "eslint-plugin-unused-imports";
import globals from "globals";
import tseslint from "typescript-eslint";

export default [
	{
		ignores: ["**/node_modules/**", "**/dist/**", "**/dist-svelte-spike/**", "**/*.min.js", "eslint.config.js"],
	},
	js.configs.recommended,
	{
		files: ["**/*.js"],
		languageOptions: {
			ecmaVersion: "latest",
			sourceType: "module",
			globals: {
				...globals.browser,
				Bun: "readonly",
			},
		},
		rules: {
			"no-unused-vars": "error",
			"unused-imports/no-unused-imports": "error",
		},
		plugins: {
			"unused-imports": unusedImports,
		},
	},
	{
		files: ["**/*.ts"],
		languageOptions: {
			parser: tseslint.parser,
			globals: {
				...globals.browser,
			},
		},
		rules: {
			"no-undef": "off",
			"no-unused-vars": "off",
			"@typescript-eslint/no-explicit-any": "error",
			"unused-imports/no-unused-imports": "error",
		},
		plugins: {
			"@typescript-eslint": tseslint.plugin,
			"unused-imports": unusedImports,
		},
	},
	eslintConfigPrettier,
];
