@echo off
rem Windows entry: delegates to run.ps1 (built-in PowerShell, no Git Bash needed)
setlocal
"%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File "%~dp0run.ps1" %*
exit /b %errorlevel%
