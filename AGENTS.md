# Working rules

## Documentation language

- All prose in `README.md`, `docs/` and `GLOSSARY.md` must use ASD-STE100 Simplified Technical English.
- Use the active voice and present tense.
- Write one instruction per sentence.
- Use "must" for a requirement and "can" for a possibility.
- Put the condition before the action.

## Domain language

- Use the terms in `GLOSSARY.md` in domain code, tests and documentation.
- Use one term for one concept. Do not add a synonym when a glossary term exists.
- Add a term to `GLOSSARY.md` before you use it in domain code, tests or documentation.

## Code

- Format the code with `gofumpt`.
- Sort the fields of every struct and the methods of every interface alphabetically.
- Give every public function, type, struct and interface a preceding comment. The comment is a proper sentence.
- Keep the cyclomatic complexity of each function below 10.
- Wrap errors with `%w` and add context.
- Pass `context.Context` as the first parameter.
- Use integer cents for money. Never use floating point.

## Tests

- Always use table-driven tests. Define named cases and run each case with `t.Run`.
- Write each test case name as a proper sentence. For example, `Returns a positive amount.`
- Put each field of a test case on its own line.
- Use only `args`, `fields` and `want` as properties of a test table struct.
- Name the result variable `res`, never `got`.
- Name a test `TestType_Method_Condition`. Use PascalCase for each part. For example, `TestAccount_Debit_RejectsAmountBelowZero`.
- Each test checks one behaviour. No test depends on another test.
