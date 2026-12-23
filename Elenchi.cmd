@echo off
rem Opens the Elenchi launcher (docs/LAUNCHER.md).
where pythonw >nul 2>nul || (echo Python 3 est introuvable : installe-le depuis python.org. & pause & exit /b 1)
start "" pythonw "%~dp0scripts\launcher.pyw"
