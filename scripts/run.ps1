#requires -version 5
# Windows 启动脚本，等价于 scripts/run.sh（不依赖 Git Bash）

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot

$jarExplicit = [bool]$env:CLIFF_JAR
$jar = if ($env:CLIFF_JAR) { $env:CLIFF_JAR } else { Join-Path $root "cliff.jar" }
$port = if ($env:SERVER_PORT) { $env:SERVER_PORT } else { "8080" }
$dataDir = if ($env:CLIFF_DATA_DIR) { $env:CLIFF_DATA_DIR } else { Join-Path $root "data" }
$dev = $false

function Show-Usage {
  Write-Output '用法: scripts\run.bat [--jar 文件] [--port 8080] [--data-dir 目录] [--dev]'
  Write-Output '默认允许内网明文 HTTP（不要暴露公网）；登录/注册/模型设置请求体默认自动加密。'
  Write-Output '本地调试可设 CLIFF_TRANSPORT_ENCRYPTION=false 关闭加密；--dev 仅监听 127.0.0.1 且默认关闭加密。'
}

function Fail([string]$Message) {
  [Console]::Error.WriteLine($Message)
  exit 2
}

$i = 0
while ($i -lt $args.Count) {
  $a = [string]$args[$i]
  switch ($a) {
    "--help" { Show-Usage; exit 0 }
    "-h"     { Show-Usage; exit 0 }
    "--dev"  { $dev = $true; $i++ }
    default {
      if ($a -in @("--jar", "--port", "--data-dir")) {
        if ($i + 1 -ge $args.Count) { Fail "缺少参数: $a" }
        $v = [string]$args[$i + 1]
        switch ($a) {
          "--jar"      { $jar = $v; $jarExplicit = $true }
          "--port"     { $port = $v }
          "--data-dir" { $dataDir = $v }
        }
        $i += 2
      }
      else {
        [Console]::Error.WriteLine("未知参数: $a")
        [Console]::Error.WriteLine('用法: scripts\run.bat [--jar 文件] [--port 8080] [--data-dir 目录] [--dev]')
        exit 2
      }
    }
  }
}

$portNum = 0
if (-not [int]::TryParse($port, [ref]$portNum) -or $portNum -lt 1 -or $portNum -gt 65535) {
  Fail "端口必须为 1～65535 的整数。"
}

if (-not (Test-Path -LiteralPath $jar -PathType Leaf)) {
  $fallback = Join-Path $root "target\cliff.jar"
  if (-not $jarExplicit -and (Test-Path -LiteralPath $fallback -PathType Leaf)) {
    $jar = $fallback
  }
  else {
    Fail "找不到 JAR: $jar；请先执行 mvn -Pweb clean package。"
  }
}

if ([string]::IsNullOrWhiteSpace($dataDir)) {
  Fail "数据目录不能为空。"
}

$javaBin = if ($env:JAVA_BIN) { $env:JAVA_BIN } else { "java" }
$verOutput = ""
try {
  # java -version 输出到 stderr；PS 5.1 下 2>&1 会被当成终止性错误，改用 ProcessStartInfo 捕获
  $psi = New-Object System.Diagnostics.ProcessStartInfo
  $psi.FileName = $javaBin
  $psi.Arguments = "-version"
  $psi.UseShellExecute = $false
  $psi.RedirectStandardOutput = $true
  $psi.RedirectStandardError = $true
  $psi.CreateNoWindow = $true
  $proc = [System.Diagnostics.Process]::Start($psi)
  $verOutput = $proc.StandardError.ReadToEnd() + $proc.StandardOutput.ReadToEnd()
  $proc.WaitForExit()
}
catch {
  Fail "需要 Java 17 或更高版本。"
}
$m = [regex]::Match($verOutput, 'version\s+"(\d+)')
if (-not $m.Success -or [int]$m.Groups[1].Value -lt 17) {
  Fail "需要 Java 17 或更高版本。"
}

$optsStr = if ($env:JAVA_OPTS) { $env:JAVA_OPTS } else { "-Xms128m -Xmx768m" }
$jvmArgs = @($optsStr -split '\s+' | Where-Object { $_ })

$runArgs = @($jvmArgs) + @(
  "-jar", $jar,
  "--server.port=$portNum",
  "--cliff.data-dir=$dataDir"
)
if ($dev) {
  $runArgs += @("--spring.profiles.active=dev", "--server.address=127.0.0.1")
}

& $javaBin @runArgs
exit $LASTEXITCODE
