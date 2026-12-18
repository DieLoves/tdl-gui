---
title: "迁移"
weight: 50
---

# 迁移

备份或恢复您的数据

## 备份

将您的数据备份到文件中。默认值：`<date>.backup.tdl`。该文件包含您的会话，因此只有您可以读取，并且 tdl 不会覆盖已存在的文件。

{{< command >}}
tdl backup
{{< /command >}}

或者指定输出文件：

{{< command >}}
tdl backup -d /path/to/custom.tdl
{{< /command >}}

## 恢复

从备份文件中恢复您的数据。现有的命名空间数据会被覆盖：tdl 会列出备份中的命名空间，标出将被覆盖的部分并请求确认。备份文件可以完全访问其中的账户，请只恢复您自己的备份。

{{< command >}}
tdl recover -f /path/to/custom.backup.tdl
{{< /command >}}

## 迁移

将数据迁移到另一个存储中

查看[存储](/zh/guide/global-config/#--storage)以获取存储选项的详细信息。

迁移当前存储到文件类型存储：
{{< command >}}
tdl migrate --to type=file,path=/path/to/data.json
{{< /command >}}

迁移自定义存储到文件类型存储：
{{< command >}}
tdl migrate --storage type=bolt,path=/path/to/data-directory  --to type=file,path=/path/to/data.json
{{< /command >}}
