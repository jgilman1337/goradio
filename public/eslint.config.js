import js from "@eslint/js";
import globals from "globals";
import eslintConfigPrettier from "eslint-config-prettier";

export default [
	{
		ignores: [
			"**/node_modules/**",
			"**/dist/**",
			"**/dist-svelte-spike/**",
			"**/*.min.js",
			"eslint.config.js",
		],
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
	},
	eslintConfigPrettier,
];
