// Unity helper for build-smoke-runner (synthetic example, not tied to any game).
// Add it to the game. Start the player with: -logFile - --smoke-data-dir <folder>
// The runner reads the player log from standard output and follows SMOKE: markers.
using System;
using System.IO;
using UnityEngine;

public static class SmokeSupport
{
    /// <summary>Folder for saves and settings when --smoke-data-dir is given, otherwise null.</summary>
    public static string DataDir { get; private set; }

    [RuntimeInitializeOnLoadMethod(RuntimeInitializeLoadType.BeforeSceneLoad)]
    private static void ReadArguments()
    {
        string[] args = Environment.GetCommandLineArgs();
        for (int i = 0; i < args.Length - 1; i++)
        {
            if (args[i] == "--smoke-data-dir")
            {
                DataDir = args[i + 1];
                Directory.CreateDirectory(DataDir);
            }
        }
    }

    /// <summary>Writes a marker line such as SMOKE:menu_ready to the log.</summary>
    public static void Marker(string name)
    {
        Debug.Log("SMOKE:" + name);
    }

    /// <summary>Use DataDir (when set) instead of Application.persistentDataPath for saves.</summary>
    public static string SaveRoot()
    {
        return DataDir ?? Application.persistentDataPath;
    }
}
