
# Quick Go vs C# performance evaluation

dir "C:\a\large-file.json"
38 Mb

C:\DVT\fgo\Apps\JsonParserNetFramework\JsonParserNetFramework\bin\Release\JsonParserNetFramework.exe "C:\a\large-file.json"
2.88s

C:\DVT\fgo\Apps\jsonParserNetCore\jsonParserNetCore\bin\Release\net10.0\jsonParserNetCore.exe "C:\a\large-file.json"
1.13s
61%
2.88-(2.88*61/100)

C:\DVT\fgo\Apps\jsonParser\bin\jsonParser.exe "C:\a\large-file.json"
0.87s
23%
1.13-(1.13*23/100)



Go online ide
https://go.dev
https://go.dev/tour/moretypes/25
