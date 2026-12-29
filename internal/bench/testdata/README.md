# Migration reference

The oracle in `python.json` was exported from commit
`7d697d816fa4122c1dddd1bcd99ab0f27e038232` before switching runtimes.
The SHA-256 values identify the exact public suite and profile. The 188 test
method names are an inventory, not an assertion that each method ran.

* The score table covers all combinations of missing, zero, intermediate
  and perfect component scores, with and without judging.
* The verdict table covers numeric strings, range clamping, the pass boundary
  and hallucination penalties.
* Four profile aggregates cover all outcomes, complete success, complete
  infrastructure failure and a mixed run.

Regenerate by evaluating the original final_score, normalize_verdict and
defensive_security.aggregate functions on the recorded inputs. For each profile
use t0, t1, ... with 1.5 second duration, correctness 8 and completeness 7.
Keep hardware-dependent timings out of equality assertions.

Compatibility includes test, judge and compare, custom results directories,
per-test and summary JSON, Markdown and HTML, independent judge credentials,
and profile attempts. Intentional changes include fail-closed execution of
untrusted artifacts, provenance checks on reuse and rankings, and no API
credential fallback between distinct endpoints.
