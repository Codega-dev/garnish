# garnish / pages / theme

The Theme page edits the app's theme: fonts, typography roles, shape roles,
colour families and spacing. Changes persist through the theme store and
preview live.

<!-- Repo-side source for the server page garnish/pages/theme.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## What the user can do

- Pick fonts for each typography role and preview them.
- Adjust shape roles (Sharp, Soft, Pill) and spacing.
- Edit colour families and categorical slots.
- Reset a categorical slot.

## Data it reads and writes

- The active `theme.Tokens` and text styles, seeded from the theme store.
- Font options from the font store (`fontstore.Env`).
- Persists edits on blur through the theme store.

## States

- Loading: font options and theme tokens load on build/populate.
- Empty: unconfigured roles fall back to defaults.
- Error: invalid edits are ignored; the page keeps the last valid values.
EOF
echo done