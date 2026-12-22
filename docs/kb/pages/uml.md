# garnish / pages / uml

The UML page designs class diagrams bound to omni tables: classes, attributes
and associations, with schema apply/preview. It reuses the container template
flow.

<!-- Repo-side source for the server page garnish/pages/uml.md.
     Edit HERE and push with kbupload (root docs/kb/pages, dest prefix
     "garnish/pages"); the server copy is replaced wholesale on upload. -->

## What the user can do

- Edit the diagram (classes, attributes, associations) on the canvas.
- Apply or preview the resulting schema.
- Import alterable fragments.

## Data it reads and writes

- The bound document model (`models.Document`) and its schema.
- Schema apply/preview through omni.

## States

- Loading: document and schema load on wire.
- Empty: a blank diagram with no classes.
- Error: schema apply failures surface to the user.
EOF
echo done