import js from '@eslint/js';
import globals from 'globals';
import tseslint from 'typescript-eslint';
import reactHooks from 'eslint-plugin-react-hooks';

// Fremde Inserat-Texte nie als HTML rendern.
const fremderInhalt = [
  { selector: "JSXAttribute[name.name='dangerouslySetInnerHTML']", message: 'Kein ungefiltertes HTML (SR-33).' },
];

// Native Bedienelemente sehen nach Browser-Standard aus. Dafür gibt es Bausteine in src/ui.
const eigeneBedienelemente = [
  { selector: "JSXOpeningElement[name.name=/^(select|option|textarea)$/]", message: 'Kein natives Element: Auswahl, TextBereich oder ein anderer Baustein aus ui/.' },
  {
    selector: "JSXOpeningElement[name.name='input']:not(:has(JSXAttribute[name.name='type'][value.value=/^(file|hidden)$/]))",
    message: 'Kein rohes input: TextFeld, SuchFeld, Haken, Segment oder Toggle aus ui/ nehmen (nur type="file" und "hidden" sind erlaubt).',
  },
];

export default tseslint.config(
  { ignores: ['node_modules', 'public'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  reactHooks.configs.flat.recommended,
  {
    files: ['**/*.{ts,tsx}'],
    languageOptions: { globals: globals.browser },
    rules: { 'no-restricted-syntax': ['error', ...fremderInhalt, ...eigeneBedienelemente] },
  },
  // Die Bausteine in ui/ dürfen die nativen Elemente selbst verwenden; alle anderen nehmen die Bausteine.
  {
    files: ['src/ui/**/*.{ts,tsx}'],
    rules: { 'no-restricted-syntax': ['error', ...fremderInhalt] },
  },
  { files: ['*.config.{js,ts}'], languageOptions: { globals: globals.node } },
);
