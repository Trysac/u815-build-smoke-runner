# Unreal snippet (not compiled or run yet)

This snippet is a starting point; it has not been built against a real Unreal project.
Start the game with `-UserDir=<folder> -stdout -FullStdOutLogOutput` so the runner can read the log from standard output.

```cpp
// In a GameInstance or a module startup function.
#include "Logging/LogMacros.h"

DEFINE_LOG_CATEGORY_STATIC(LogSmoke, Log, All);

static void SmokeMarker(const TCHAR* Name)
{
    UE_LOG(LogSmoke, Display, TEXT("SMOKE:%s"), Name);
}

// Call at the right moments:
//   SmokeMarker(TEXT("menu_ready"));
//   SmokeMarker(TEXT("match_started"));
```

The plan has `"engine": "unreal"`; the runner then passes `-UserDir=<new folder>` so saves and settings go to a new folder.
Whether the game honours `-UserDir=` must be checked in the real project; when it does not, set `"isolation": false` in the plan and the runner backs up the save folder and reports "not isolated".
