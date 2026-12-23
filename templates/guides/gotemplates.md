---
page_title: "Advanced use cases with Go templating"
subcategory: "Guides"
description: |-

---

# Parametrization with Templates and Tokens

Various Microsoft Fabric items (such as Notebook, Report, Semantic Model, Spark Job Definition) use "Definition" for configuration. This object outlines the structure and format of the item. Each Fabric item's definition includes essential system files that specify its characteristics, with different formats and required files for each type.

Definition parts often contain elements that need customization to suit your needs. To make them dynamic, use Go templates. A template file with tokens (key-value pairs) can create dynamic content based on variables and functions in Go.

[Go template](https://pkg.go.dev/text/template) is a templating engine integrated into the Go programming language (a key component of Terraform Provider). It lets you create templates with placeholders and populate them with dynamic data. When used in conjunction with Go templating, Configuration as Code through Terraform Provider for Microsoft Fabric can address complex scenarios for managing and deploying Fabric item definitions.

~> If you opt to use Go templating, we cannot promise assistance for any problems or complications that might occur. We recommend proceeding carefully and ensuring that you have the required expertise to handle any potential issues.

## Template file

In this example, the JSON template contains the payload that will be uploaded to the Fabric API endpoint for the Report. It allows you to reference all defined parameters of the configuration via `{{ .PARAMETER_NAME }}` syntax. For example, `definition.json` uses `{{ .SemanticModelID }}` parameter what you can specified in the `tokens` section in you terraform file:

```json
{
 "version": "4.0",
 "datasetReference": {
  "byPath": null,
  "byConnection": {
   "connectionString": null,
   "pbiServiceModelId": null,
   "pbiModelVirtualServerName": "sobe_wowvirtualserver",
   "pbiModelDatabaseName": "{{ .SemanticModelID }}",
   "name": "EntityDataSource",
   "connectionType": "pbiServiceXmlaStyleLive"
  }
 }
}
```

## Available Go template functions

The Provider includes multiple helper functions offered by the [sprout](https://docs.atom.codes/sprout) library, which you can use within the template file.

-> The Terraform Provider for Microsoft Fabric leverages Go templates, which enable the creation of more intricate templates. However, we strongly advise keeping your templates straightforward. Simply reference variables using `{{ .PARAMETER_NAME }}`.

- [Conversion](https://docs.atom.codes/sprout/registries/conversion) - The Conversion includes a collection of functions designed to convert one data type to another directly within your templates. This allows for seamless type transformations.
- [Checksum](https://docs.atom.codes/sprout/registries/checksum) - The Checksum offers functions to generate and verify checksums, ensuring data integrity. It supports various algorithms for reliable error detection and data validation.
- [Encoding](https://docs.atom.codes/sprout/registries/encoding) - The Encoding offers methods for encoding and decoding data in different formats, allowing for flexible data representation and storage within your templates.
- [Maps](https://docs.atom.codes/sprout/registries/maps) - The Maps offers tools for creating, manipulating, and interacting with map data structures, facilitating efficient data organization and retrieval.
- [Numeric](https://docs.atom.codes/sprout/registries/numeric) - The Numeric includes a range of utilities for performing numerical operations and calculations, making it easier to handle numbers and perform math functions in your templates.
- [Random](https://docs.atom.codes/sprout/registries/random) - The Random provides functions to generate random numbers, strings, and other data types, useful for scenarios requiring randomness or unique identifiers.
- [Regexp](https://docs.atom.codes/sprout/registries/regexp) - The Regexp includes functions for pattern matching and string manipulation using regular expressions, providing powerful text processing capabilities.
- [Semver](https://docs.atom.codes/sprout/registries/semver) - The Semver is designed to handle semantic versioning, offering functions to compare and manage version numbers consistently across your projects.
- [Slices](https://docs.atom.codes/sprout/registries/slices) - The Slices provides utilities for working with slice data structures, including functions for filtering, sorting, and transforming slices in a flexible manner.
- [Std](https://docs.atom.codes/sprout/registries/std) - The Std provides a set of standard functions for common tasks, included by default, making it easy to perform basic operations without additional setup
- [Strings](https://docs.atom.codes/sprout/registries/strings) - The Strings offers a comprehensive set of functions for manipulating strings, including formatting, splitting, joining, and other common string operations.
- [Time](https://docs.atom.codes/sprout/registries/time) - The Time provides tools to manage and manipulate dates, times, and time-related calculations, making it easy to handle time-based data in your projects.
- [Uniqueid](https://docs.atom.codes/sprout/registries/uniqueid) - The Uniqueid offers functions to generate unique identifiers, such as UUIDs, which are essential for creating distinct and traceable entities in your applications.

Unsupported function groups in the provider what are available in sprout: [Crypto](https://docs.atom.codes/sprout/registries/crypto), [Env](https://docs.atom.codes/sprout/registries/env), [Filesystem](https://docs.atom.codes/sprout/registries/filesystem), [Reflect](https://docs.atom.codes/sprout/registries/reflect).

## Migration guide: template syntax and breaking changes

Provider v2 updates template functions to place the target value **last** (in Go templates, `x | fn a` passes `x` as the last argument: `fn a x`) and introduces breaking syntax and output changes. Some updates can be made safely in v1; others must wait for v2.

> **Expected provider v2 date:** March 1, 2027.

~> The linked [sprout](https://docs.atom.codes/sprout) documentation reflects v2 (target-last) syntax. If you are on provider v1, keep the v1 argument order for the four regex functions in the v2-only table below.

### Prepare now in provider v1 (works in v1 and v2)

| Functions | Previous syntax | Updated syntax (v1 and v2) |
| --------- | --------------- | -------------------------- |
| `get`, `set`, `unset`, `hasKey`, `pick`, `omit` | Map first (`get $dict "key"`) | Map last (`$dict \| get "key"` or `get "key" $dict`) |
| `append`, `prepend`, `slice`, `without` (scalar or index args) | List first (`append $list "val"`, `slice $list 0 2`, `without $list "a"`) | List last (`$list \| append "val"`, `$list \| slice 0 2`, `$list \| without "a"`) |
| `must*` aliases (`mustRegexFind`, `mustRegexFindAll`, `mustRegexMatch`, `mustRegexSplit`, `mustRegexReplaceAll`, `mustRegexReplaceAllLiteral`, `mustAppend`, `mustPrepend`, `mustSlice`, `mustWithout`, `mustMerge`, `mustMergeOverwrite`) | `must*` alias names | Corresponding function without `must` (the `mustRegex*` aliases are removed in v2; keep v1 argument order for regex until v2) |
| `dig` consecutive, leading, or trailing dots | Dotted empty key (`dig "a..b" $dict`, `dig ".a" $dict`, `dig "a." $dict`) | Separate `""` key argument (`dig "a" "" "b" $dict`, `dig "" "a" $dict`, `dig "a" "" $dict`) |

### Update at provider v2 (v2-only)

| Functions | Provider v1 syntax | Provider v2 syntax |
| --------- | ------------------ | ------------------ |
| `regexFindAll`, `regexSplit` | Pattern, input, limit (`regexFindAll $re $s -1`) | Pattern, limit, input (`$s \| regexFindAll $re -1` or `regexFindAll $re -1 $s`) |
| `regexReplaceAll`, `regexReplaceAllLiteral` | Pattern, input, replacement (`regexReplaceAll $re $s $r`) | Pattern, replacement, input (`$s \| regexReplaceAll $re $r` or `regexReplaceAll $re $r $s`) |

~> Do not change `regexFindAll`, `regexSplit`, `regexReplaceAll`, or `regexReplaceAllLiteral` argument order in v1. `regexFindAll` and `regexSplit` will fail, and `regexReplaceAll` and `regexReplaceAllLiteral` take three strings so they will not error and will silently swap the input and replacement text.

**Main v2 breaking behavior changes:**

- **`append`, `prepend`, and `without` with list or `nil` values:** passing a list (appending a nested list as a single element; use `concat` to merge two lists) or `nil` value to `append`/`prepend`, or `nil` to `without`, fails in v1 and is supported only in v2 using list-last syntax (for example, `$list | append (list "x")`).
- **`slice` with one argument:** requires a list or slice (scalars and `nil` fail) and returns `nil` for an empty list—for example, `slice (list) | toJson` changes from `[]` to `null` (`slice` with indices on a non-empty list, such as `$list | slice 0 2`, is unaffected).
- **`dig` key escaping and empty keys:** normal nested lookups like `dig "a.b" $dict` are unchanged. Escaping only applies if a key itself contains a literal `.` or `\`, where `\` escapes them; double-escape inside Go template string literals (`dig "a\\.b" $dict` matches key `"a.b"`, and `dig "a\\\\b" $dict` matches key `"a\b"`). Paths with consecutive, leading, or trailing dots (`"a..b"`, `".a"`, `"a."`) fail instead of looking up an empty-string key `""`—pass `""` as a separate argument (`dig "a" "" "b" $dict`).
- **`substr`:** an end index of `0` slices through the end of the string instead of returning `""` (e.g. `substr 2 0 "hello"` changes from `""` to `"llo"`).
- **Case conversion and `ellipsisBoth`:** case converters (`toCamelCase`, `toPascalCase`, `toSnakeCase`, `toKebabCase`, `toDotCase`, `toPathCase`, `toConstantCase`) apply updated word-boundary and capitalization rules and no longer add a leading separator before digits (e.g. `toCamelCase "firstName"` → `firstName`, `toPascalCase "HTMLParser"` → `HtmlParser`, `toSnakeCase "0"` → `0`), and `ellipsisBoth` counts Unicode characters (runes) rather than bytes. Both can change rendered item definitions and trigger Terraform plan diffs.
